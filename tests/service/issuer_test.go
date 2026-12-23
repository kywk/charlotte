//go:build integration

package service

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// Only the issuer is simulated. Charlotte must use discovery, exchange a
// single-use code with PKCE, and validate a signed ID token via the JWKS.
func issuer(t *testing.T, callback string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	must(t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithHeader("kid", "demo"))
	must(t, err)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	var codes sync.Map
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": srv.URL, "authorization_endpoint": srv.URL + "/authorize",
			"token_endpoint": srv.URL + "/token", "jwks_uri": srv.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: &key.PublicKey, KeyID: "demo", Algorithm: "RS256", Use: "sig"},
		}})
	})
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("redirect_uri") != callback || q.Get("client_id") != "workbench" ||
			q.Get("response_type") != "code" || q.Get("state") == "" || q.Get("nonce") == "" ||
			q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
			http.Error(w, "invalid authorization request", 400)
			return
		}
		code := rand.Text()
		codes.Store(code, q)
		http.Redirect(w, r, callback+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), 302)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		raw, ok := codes.LoadAndDelete(r.FormValue("code"))
		digest := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if !ok || r.FormValue("redirect_uri") != callback ||
			base64.RawURLEncoding.EncodeToString(digest[:]) != raw.(url.Values).Get("code_challenge") {
			http.Error(w, "invalid grant", 400)
			return
		}
		token, err := jwt.Signed(signer).Claims(map[string]any{
			"iss": srv.URL, "aud": "workbench", "sub": "subject-1", "name": "alex",
			"nonce": raw.(url.Values).Get("nonce"), "iat": time.Now().Unix(),
			"exp": time.Now().Add(time.Minute).Unix(),
		}).Serialize()
		if err != nil {
			t.Error(err)
			http.Error(w, "signing failed", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"id_token": token, "access_token": rand.Text(), "token_type": "Bearer",
		})
	})
	return srv.URL
}
