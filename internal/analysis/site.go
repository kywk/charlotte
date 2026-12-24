package analysis

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"charlotte/internal/investigation"
	"charlotte/internal/sites"

	"github.com/kywk/rudy"
)

var refPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
var errProvider = errors.New("analysis: provider not authorized")

const (
	maxTimeoutMs = 600_000
	maxTimeout   = maxTimeoutMs * time.Millisecond
)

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
	var granted []Site
	d := json.NewDecoder(strings.NewReader(os.Getenv("CHARLOTTE_ANALYSIS_SITES")))
	d.DisallowUnknownFields()
	if d.Decode(&granted) != nil || d.Decode(new(any)) != io.EOF {
		return Site{}, errProvider
	}
	for _, s := range granted {
		if s.TenantID != tenant || s.Mode != p.Mode || s.Endpoint != p.Endpoint || s.Model != p.Model ||
			s.Project != p.Project || s.Alias != p.Alias || s.CredentialRef != p.CredentialRef ||
			(s.CredentialRef == "") != (s.Credential == "") || strings.ContainsAny(s.Credential, "\r\n\x00") {
			continue
		}
		// A grant that cannot be used never starts a round.
		if _, err := s.source(); err != nil {
			return Site{}, errProvider
		}
		return s, nil
	}
	return Site{}, errProvider
}

// source converts the grant without widening it.
func (s Site) source() (rudy.Source, error) {
	if s.Mode == ModeLLM {
		source, err := sites.ModelSource(s.Endpoint, s.Model, s.Credential)
		source.Capabilities = []rudy.Capability{rudy.CapabilityJSONObject}
		source.Timeouts = timeouts
		return source, err
	}
	source, err := sites.Source(s.Endpoint, s.Credential)
	if err != nil {
		return rudy.Source{}, err
	}
	source.Timeouts = timeouts
	if s.Mode == ModeA2A {
		card := cmp.Or(s.CardURL, source.Endpoint+"/.well-known/agent-card.json")
		source.Kind, source.CardTrust.URL = rudy.SourceAgent, card
		if strings.HasPrefix(card, "http:") {
			source.Network.PrivateHTTPEndpoints = append(source.Network.PrivateHTTPEndpoints, card)
		}
	} else {
		source.Kind, source.Corgi = rudy.SourceCorgi, &rudy.CorgiConfig{ProjectID: s.Project, Alias: s.Alias}
		if s.Credential == "" {
			return rudy.Source{}, errProvider
		}
	}
	return source, source.Validate()
}

// The caller's deadline decides when to stop.
var timeouts = rudy.Timeouts{Connect: 30 * time.Second, Discover: maxTimeout, Query: maxTimeout, Inference: maxTimeout, Send: maxTimeout}

// Open returns the client for an authorized provider.
func Open(tenant string, p Provider) (Client, error) {
	site, err := Authorize(tenant, p)
	if err != nil {
		return nil, err
	}
	return site.open()
}

func (s Site) open() (Client, error) {
	source, err := s.source()
	if err != nil {
		return nil, errProvider
	}
	switch s.Mode {
	case ModeLLM:
		return newLLM(source)
	case ModeA2A:
		return newA2A(source)
	}
	return newCorgi(source)
}
