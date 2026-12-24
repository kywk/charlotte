package investigation

import (
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	sourceIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	indexPattern    = regexp.MustCompile(`^[a-z0-9.][a-z0-9._-]{0,254}$`)
	fieldPattern    = regexp.MustCompile(`^[@A-Za-z0-9_-]+(\.[@A-Za-z0-9_-]+)*$`)
)

// Authorize requires one deployment grant covering the entire request.
// Only the returned site carries the secret. Never persist it with SourceInput.
func Authorize(tenant string, s SourceInput) (Site, error) {
	if strings.TrimSpace(tenant) == "" || !validSource(s) {
		return Site{}, errors.New("invalid log source")
	}
	var sites []Site
	d := json.NewDecoder(strings.NewReader(os.Getenv("CHARLOTTE_LOG_SITES")))
	d.DisallowUnknownFields()
	if d.Decode(&sites) != nil || d.Decode(new(any)) != io.EOF {
		return Site{}, errors.New("invalid log sites")
	}
	for _, site := range sites {
		if site.TenantID != tenant || site.Endpoint != s.Endpoint || site.Environment != s.Environment ||
			site.AuthMode != s.AuthMode || site.CredentialRef != s.CredentialRef || !validSiteAuth(site) {
			continue
		}
		if validIndices(site.Indices) && !slices.ContainsFunc(s.Indices, func(index string) bool { return !slices.Contains(site.Indices, index) }) {
			return site, nil
		}
	}
	return Site{}, errors.New("log source not authorized")
}

func validSiteAuth(site Site) bool {
	switch site.AuthMode {
	case "none":
		return site.CredentialRef == "" && site.Credential == ""
	case "basic", "bearer", "apiKey":
		return sourceIDPattern.MatchString(site.CredentialRef) && strings.TrimSpace(site.Credential) != "" &&
			!strings.ContainsAny(site.Credential, "\r\n\x00")
	}
	return false
}

// ValidEndpoint accepts HTTPS origins, plus HTTP on loopback only.
func ValidEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(endpoint, "?#%\\") ||
		strings.HasSuffix(u.Host, ":") || (u.Path != "" && path.Clean(u.Path) != strings.TrimSuffix(u.Path, "/") && u.Path != "/") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	return u.Scheme == "https" || u.Scheme == "http" && (ip.IsLoopback() || strings.EqualFold(u.Hostname(), "localhost"))
}

func validIndices(indices []string) bool {
	if len(indices) == 0 {
		return false
	}
	for _, index := range indices {
		if !indexPattern.MatchString(index) || index == "." || index == ".." {
			return false
		}
	}
	return true
}

func validSource(s SourceInput) bool {
	if strings.TrimSpace(s.Name) == "" || strings.ContainsRune(s.Name, 0) || !ValidEndpoint(s.Endpoint) ||
		!sourceIDPattern.MatchString(s.Environment) || !validIndices(s.Indices) || len(s.SystemIDs) == 0 ||
		s.TimeoutMs < 1 || s.TimeoutMs > 20000 || s.MaxHits < 1 || s.MaxHits > 1000 ||
		len(s.Services) > 0 && s.Fields["service"] == "" ||
		s.TimeZone == "" || s.TimeZone == "Local" {
		return false
	}
	if _, err := time.LoadLocation(s.TimeZone); err != nil {
		return false
	}
	for _, id := range s.SystemIDs {
		if !sourceIDPattern.MatchString(id) {
			return false
		}
	}
	for _, service := range s.Services {
		if strings.TrimSpace(service) == "" || strings.ContainsRune(service, 0) {
			return false
		}
	}
	if s.Fields["timestamp"] == "" || (s.Fields["traceId"] == "" && s.Fields["errorCode"] == "") {
		return false
	}
	if s.TraceScope != "" && (!sourceIDPattern.MatchString(s.TraceScope) || s.Fields["traceId"] == "") {
		return false
	}
	for key, field := range s.Fields {
		if !fieldPattern.MatchString(field) {
			return false
		}
		if key != "message" && field == s.Fields["message"] || key != "outcome" && field == s.Fields["outcome"] {
			return false
		}
		switch key {
		case "message", "outcome", "timestamp", "traceId", "errorCode", "service", "eventId", "reference", "spanId", "parentSpanId", "requestId", "messageId", "transactionId", "correlationId", "instance", "artifact", "symbol", "operation", "failureKind", "impact", "causeSpanId", "attempt", "statusCode", "messageRole":
		default:
			return false
		}
	}
	for _, key := range s.CorrelationFields {
		switch key {
		case "requestId", "messageId", "transactionId", "correlationId", "reference", "spanId", "parentSpanId":
			if s.Fields[key] == "" {
				return false
			}
		default:
			return false
		}
	}
	return true
}
