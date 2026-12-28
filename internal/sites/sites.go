// Package sites holds the destinations a deployment has approved for outbound
// traffic. Each group has its own variable, so approving one never implies another.
package sites

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"charlotte/internal/investigation"
)

type Group string

const (
	Recognition Group = "CHARLOTTE_RECOGNITION_SITES"
	Embedding   Group = "CHARLOTTE_EMBEDDING_SITES"
	Notify      Group = "CHARLOTTE_NOTIFY_SITES"
)

const (
	OCR        = "ocr"
	Multimodal = "multimodal"
	Vectors    = "embedding"
	Email      = "email"
	Webhook    = "webhook"
)

var kinds = map[Group][]string{Recognition: {OCR, Multimodal}, Embedding: {Vectors}, Notify: {Email, Webhook}}

// Site is one approved destination. Tenants refer to it by ID and never see
// the endpoint or credential.
type Site struct {
	TenantID   string `json:"tenantId"`
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Endpoint   string `json:"endpoint"`
	Model      string `json:"model,omitempty"`
	Dimensions int    `json:"dimensions,omitempty"`
	// External marks a destination outside the deployment, which also needs
	// the consent of whoever asks for the recognition.
	External   bool   `json:"external,omitempty"`
	From       string `json:"from,omitempty"`
	Credential string `json:"credential,omitempty"`
}

var (
	ErrNotAuthorized = errors.New("sites: destination not authorized")
	idPattern        = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	listCache        struct {
		sync.RWMutex
		entries map[Group]cachedGroup
	}
	sharedClient = &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     60 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

type cachedGroup struct {
	raw   string
	sites []Site
	err   error
}

// List returns a tenant's grants. One malformed entry invalidates the group,
// because a partly read configuration would hide the mistake.
func List(g Group, tenant string) ([]Site, error) {
	raw := os.Getenv(string(g))
	if raw == "" {
		return nil, nil
	}
	all, err := parseGroup(g, raw)
	if err != nil {
		return nil, err
	}
	var own []Site
	for _, s := range all {
		if s.TenantID == tenant {
			own = append(own, s)
		}
	}
	return own, nil
}

func parseGroup(g Group, raw string) ([]Site, error) {
	listCache.RLock()
	if entry, ok := listCache.entries[g]; ok && entry.raw == raw {
		listCache.RUnlock()
		return entry.sites, entry.err
	}
	listCache.RUnlock()

	var all []Site
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	var err error
	if d.Decode(&all) != nil || d.Decode(new(any)) != io.EOF {
		err = ErrNotAuthorized
	} else {
		seen := make(map[[2]string]bool, len(all))
		for _, s := range all {
			key := [2]string{s.TenantID, s.ID}
			if seen[key] || !s.valid(g) {
				err = ErrNotAuthorized
				all = nil
				break
			}
			seen[key] = true
		}
	}
	listCache.Lock()
	if listCache.entries == nil {
		listCache.entries = make(map[Group]cachedGroup)
	}
	listCache.entries[g] = cachedGroup{raw: raw, sites: all, err: err}
	listCache.Unlock()
	return all, err
}

// Find must run before every dispatch, so a removed grant takes effect at once.
func Find(g Group, tenant, id string) (Site, error) {
	own, err := List(g, tenant)
	if err != nil {
		return Site{}, err
	}
	for _, s := range own {
		if s.ID == id {
			return s, nil
		}
	}
	return Site{}, ErrNotAuthorized
}

func (s Site) valid(g Group) bool {
	if strings.TrimSpace(s.TenantID) == "" || !idPattern.MatchString(s.ID) || !slices.Contains(kinds[g], s.Kind) ||
		strings.ContainsAny(s.Credential, "\r\n\x00") || s.External && g != Recognition ||
		(s.Kind == Vectors) != (s.Dimensions > 0) || (s.Kind == Email) != (s.From != "") ||
		(s.Kind == Multimodal || s.Kind == Vectors) != (strings.TrimSpace(s.Model) != "") {
		return false
	}
	if s.Kind != Email {
		// A receiver can only trust a webhook that it can verify.
		return investigation.ValidEndpoint(s.Endpoint) && (s.Kind != Webhook || s.Credential != "")
	}
	from, err := mail.ParseAddress(s.From)
	return err == nil && from.Address == s.From && validMailServer(s.Endpoint)
}

// Mail uses TLS from the start (smtps) or STARTTLS (submission). Plain smtp is
// limited to loopback.
func validMailServer(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.Port() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	switch u.Scheme {
	case "smtps", "submission":
		return true
	case "smtp":
		ip, err := netip.ParseAddr(u.Hostname())
		return err == nil && ip.IsLoopback()
	}
	return false
}

// Client never follows redirects, which could move content to a destination
// nobody approved. Callers bound each request with a context deadline.
func Client() *http.Client {
	return sharedClient
}
