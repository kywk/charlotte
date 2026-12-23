package analysis

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	jose "github.com/go-jose/go-jose/v4"
)

func newCorgi(site Site) Client { return &a2aClient{site: site, gateway: true} }

func (c *a2aClient) gatewayCard(ctx context.Context, base string) (string, []byte) {
	project, alias := c.site.Project, c.site.Alias
	if !refPattern.MatchString(project) || !refPattern.MatchString(alias) || !validSegment(project) || !validSegment(alias) {
		return "", nil
	}
	prefix := base + "/v1/projects/"
	suffix := "/agents/" + alias
	var agent struct{ Alias, CardURL string }
	discovery := c.request(ctx, prefix+project+suffix, nil, nil)
	if json.Unmarshal(discovery.body, &agent) != nil || agent.Alias != alias {
		return "", nil
	}
	// Discovery resolves a project slug to its canonical ID.
	id := strings.TrimSuffix(strings.TrimPrefix(agent.CardURL, prefix), suffix+cardPath)
	root := prefix + id + suffix
	if !refPattern.MatchString(id) || !validSegment(id) || agent.CardURL != root+cardPath {
		return "", nil
	}
	raw := c.request(ctx, agent.CardURL, nil, nil).body
	if raw == nil {
		return "", nil
	}
	var keys jose.JSONWebKeySet
	jwks := c.request(ctx, base+"/v1/.well-known/jwks.json", nil, nil)
	if json.Unmarshal(jwks.body, &keys) != nil {
		return "", nil
	}
	return root, verifiedCard(raw, keys)
}

func verifiedCard(raw []byte, keys jose.JSONWebKeySet) []byte {
	var card map[string]any
	if !utf8.Valid(raw) || json.Unmarshal(raw, &card) != nil {
		return nil
	}
	signatures, _ := card["signatures"].([]any)
	delete(card, "signatures")
	payload := appendCanonical(nil, card)
	for _, entry := range signatures {
		sig, _ := entry.(map[string]any)
		protected, _ := sig["protected"].(string)
		signature, _ := sig["signature"].(string)
		jws, err := jose.ParseDetached(protected+".."+signature, payload, []jose.SignatureAlgorithm{jose.EdDSA})
		if err != nil {
			continue
		}
		kid := jws.Signatures[0].Protected.KeyID
		matches := keys.Key(kid)
		if kid == "" || len(matches) != 1 {
			continue
		}
		key := matches[0]
		pub, ok := key.Key.(ed25519.PublicKey)
		if !ok || key.Use != "" && key.Use != "sig" || key.Algorithm != "" && key.Algorithm != "EdDSA" {
			continue
		}
		if _, err := jws.Verify(pub); err == nil {
			return payload
		}
	}
	return nil
}

// RFC 8785 orders keys by UTF-16 and leaves HTML and line separators intact.
func appendCanonical(dst []byte, v any) []byte {
	switch x := v.(type) {
	case map[string]any:
		keys := slices.SortedFunc(maps.Keys(x), func(a, b string) int {
			return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
		})
		dst = append(dst, '{')
		for i, k := range keys {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = appendCanonical(dst, k)
			dst = appendCanonical(append(dst, ':'), x[k])
		}
		return append(dst, '}')
	case []any:
		dst = append(dst, '[')
		for i, item := range x {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = appendCanonical(dst, item)
		}
		return append(dst, ']')
	case string:
		dst = append(dst, '"')
		for _, r := range x {
			if r < ' ' || r == '"' || r == '\\' {
				quoted, _ := json.Marshal(string(r))
				dst = append(dst, quoted[1:len(quoted)-1]...)
			} else {
				dst = utf8.AppendRune(dst, r)
			}
		}
		return append(dst, '"')
	case float64:
		if x == 0 {
			return append(dst, '0')
		}
	}
	scalar, _ := json.Marshal(v)
	return append(dst, scalar...)
}
