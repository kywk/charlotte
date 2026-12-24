package sites

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/kywk/rudy"
)

const credentialRef = "site"

// The deployment names every destination exactly, so it may also be an internal one.
var internalNetworks = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7", "127.0.0.0/8", "::1/128"}

// Source describes an approved AI endpoint. The caller adds the kind, checks
// the result with Validate, bounds each request with a deadline and never
// persists it.
func Source(endpoint, credential string) (rudy.Source, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return rudy.Source{}, ErrNotAuthorized
	}
	// Grants may hold a fully qualified host, which Rudy rejects.
	if name := u.Hostname(); strings.HasSuffix(name, ".") {
		u.Host = strings.Replace(u.Host, name, strings.TrimSuffix(name, "."), 1)
	}
	s := rudy.Source{ID: "site", Version: "1", Endpoint: strings.TrimRight(u.String(), "/"),
		Network: rudy.NetworkPolicy{Allowlist: internalNetworks, MaxResponseBytes: 1 << 20}}
	if credential != "" {
		s.CredentialRef = credentialRef
		s.Runtime.Credentials = rudy.MemoryResolver{credentialRef: credential}
	}
	if u.Scheme == "http" {
		s.Network.PrivateHTTPEndpoints = []string{s.Endpoint}
	}
	proxy, err := http.ProxyFromEnvironment(&http.Request{URL: u})
	if err != nil {
		return rudy.Source{}, ErrNotAuthorized
	}
	if proxy != nil {
		s.Network.ProxyURL = proxy.String()
		if proxy.Scheme == "http" {
			s.Network.PrivateHTTPEndpoints = append(s.Network.PrivateHTTPEndpoints, s.Network.ProxyURL)
		}
	}
	return s, nil
}

// ModelSource describes an approved OpenAI-compatible endpoint.
func ModelSource(endpoint, model, credential string) (rudy.Source, error) {
	s, err := Source(endpoint, credential)
	if err != nil {
		return rudy.Source{}, err
	}
	s.Kind, s.Protocol, s.Model = rudy.SourceModel, rudy.ChatCompletions, strings.TrimSpace(model)
	if s.Validate() != nil {
		return rudy.Source{}, ErrNotAuthorized
	}
	return s, nil
}
