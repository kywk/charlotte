package analysis

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"

	"charlotte/internal/investigation"
)

var refPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
var errProvider = errors.New("analysis: provider not authorized")

const maxTimeoutMs = 600_000

func (p Provider) Valid() bool {
	if !investigation.ValidEndpoint(p.Endpoint) || p.TimeoutMs < 1 || p.TimeoutMs > maxTimeoutMs ||
		p.CredentialRef != "" && !refPattern.MatchString(p.CredentialRef) {
		return false
	}
	switch p.Mode {
	case ModeLLM:
		return strings.TrimSpace(p.Model) != "" && p.Project == "" && p.Alias == ""
	case ModeA2A:
		return p.Model == "" && p.Project == "" && p.Alias == ""
	case ModeCorgi:
		return p.Model == "" && refPattern.MatchString(p.Project) && refPattern.MatchString(p.Alias)
	}
	return false
}

// Authorize finds the deployment grant for this exact destination. Call it
// before every dispatch and lookup, so a removed grant takes effect at once.
func Authorize(tenant string, p Provider) (Site, error) {
	if strings.TrimSpace(tenant) == "" || !p.Valid() {
		return Site{}, errProvider
	}
	var sites []Site
	d := json.NewDecoder(strings.NewReader(os.Getenv("CHARLOTTE_ANALYSIS_SITES")))
	d.DisallowUnknownFields()
	if d.Decode(&sites) != nil || d.Decode(new(any)) != io.EOF {
		return Site{}, errProvider
	}
	for _, s := range sites {
		if s.TenantID != tenant || s.Mode != p.Mode || s.Endpoint != p.Endpoint || s.Model != p.Model ||
			s.Project != p.Project || s.Alias != p.Alias || s.CredentialRef != p.CredentialRef ||
			(s.CredentialRef == "") != (s.Credential == "") || strings.ContainsAny(s.Credential, "\r\n\x00") {
			continue
		}
		return s, nil
	}
	return Site{}, errProvider
}

// Open returns the client for an authorized provider.
func Open(tenant string, p Provider) (Client, error) {
	site, err := Authorize(tenant, p)
	if err != nil {
		return nil, err
	}
	switch site.Mode {
	case ModeLLM:
		return newLLM(site), nil
	case ModeA2A:
		return newA2A(site), nil
	case ModeCorgi:
		return newCorgi(site), nil
	}
	return nil, errProvider
}

// Redirects could move a packet to a destination nobody approved. Callers
// bound each request with a context deadline.
func httpClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
