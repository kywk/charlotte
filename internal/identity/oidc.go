package identity

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
)

type oidcLogin struct {
	issuer   string
	config   oauth2.Config
	verifier *oidc.IDTokenVerifier
	client   *http.Client
}

func allowedEndpoint(u *url.URL) bool {
	if u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	host := u.Hostname()
	return u.Scheme == "https" || u.Scheme == "http" && (strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback())
}

func (s *Server) configureOIDC() error {
	origin := os.Getenv("CHARLOTTE_ORIGIN")
	issuer := os.Getenv("CHARLOTTE_OIDC_ISSUER")
	id := os.Getenv("CHARLOTTE_OIDC_CLIENT_ID")
	secret := os.Getenv("CHARLOTTE_OIDC_CLIENT_SECRET")
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !allowedEndpoint(u) || u.RawQuery != "" || u.ForceQuery || u.Path != "" && u.Path != "/" {
			return errors.New("invalid CHARLOTTE_ORIGIN")
		}
		s.secure = u.Scheme == "https"
		origin = u.Scheme + "://" + u.Host
	}
	if issuer == "" && id == "" && secret == "" {
		return nil
	}
	u, err := url.Parse(issuer)
	if err != nil || !allowedEndpoint(u) || u.RawQuery != "" || u.ForceQuery || id == "" || secret == "" || origin == "" {
		return errors.New("invalid or incomplete OIDC configuration")
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	provider, err := oidc.NewProvider(oidc.ClientContext(context.Background(), client), issuer)
	if err != nil {
		return errors.New("OIDC discovery failed")
	}
	endpoint := provider.Endpoint()
	var metadata struct {
		Keys string `json:"jwks_uri"`
	}
	if err := provider.Claims(&metadata); err != nil {
		return errors.New("invalid OIDC metadata")
	}
	for _, raw := range []string{endpoint.AuthURL, endpoint.TokenURL, metadata.Keys} {
		u, err := url.Parse(raw)
		if err != nil || !allowedEndpoint(u) {
			return errors.New("invalid OIDC endpoint")
		}
	}
	s.oidc = &oidcLogin{issuer: issuer, client: client, verifier: provider.Verifier(&oidc.Config{ClientID: id}),
		config: oauth2.Config{ClientID: id, ClientSecret: secret, Endpoint: endpoint, RedirectURL: origin + "/auth/callback", Scopes: []string{oidc.ScopeOpenID}}}
	return nil
}

const flowCookie = "charlotte_oidc"

func (s *Server) startOIDC(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil {
		problem(w, 503, "oidc_unavailable")
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	tenant := q.Get("tenant")
	if err != nil || q.Has("tenant") && (len(q["tenant"]) != 1 || !loginTenant.MatchString(tenant)) {
		problem(w, 400, "invalid_tenant")
		return
	}
	state, browser, nonce, verifier := rand.Text(), rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	// An omitted tenant is unambiguous only for a single configured tenant.
	result, err := s.DB.Exec(r.Context(), `WITH eligible AS (
 SELECT id FROM tenants WHERE oidc_issuer=$1 AND ($2='' OR id=$2)
 ), expired AS (DELETE FROM oidc_flows WHERE expires_at<=now())
 INSERT INTO oidc_flows(digest,tenant_id,nonce,verifier,expires_at)
 SELECT $3,id,$4,$5,now()+interval '5 minutes' FROM eligible WHERE (SELECT count(*) FROM eligible)=1`,
		s.oidc.issuer, tenant, credentialDigest(state+"."+browser), nonce, verifier)
	if err != nil {
		problem(w, 503, "unavailable")
		return
	}
	if result.RowsAffected() != 1 {
		problem(w, 400, "invalid_tenant")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.cookie(w, flowCookie, browser, 300)
	http.Redirect(w, r, s.oidc.config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), http.StatusFound)
}

func (s *Server) finishOIDC(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	if s.oidc == nil {
		problem(w, 503, "oidc_unavailable")
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	cookies := r.CookiesNamed(flowCookie)
	if err != nil || len(q["state"]) != 1 || q.Get("state") == "" || len(cookies) != 1 {
		problem(w, 401, "invalid_state")
		return
	}
	// Consume before exchanging the code. A failed exchange cannot be retried
	// and a request from a different browser cannot consume the real flow.
	var tenant, nonce, verifier string
	err = s.DB.QueryRow(r.Context(), `DELETE FROM oidc_flows WHERE digest=$1 AND expires_at>now()
 RETURNING tenant_id,nonce,verifier`, credentialDigest(q.Get("state")+"."+cookies[0].Value)).Scan(&tenant, &nonce, &verifier)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 401, "invalid_state")
		return
	}
	if err != nil {
		problem(w, 503, "unavailable")
		return
	}
	s.cookie(w, flowCookie, "", -1)
	if q.Has("error") || len(q["code"]) != 1 || q.Get("code") == "" {
		s.denyLogin(w, r, tenant)
		return
	}
	ctx := oidc.ClientContext(r.Context(), s.oidc.client)
	token, err := s.oidc.config.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		s.denyLogin(w, r, tenant)
		return
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := s.oidc.verifier.Verify(ctx, raw)
	if err != nil || id.Nonce != nonce || id.Issuer != s.oidc.issuer || id.Subject == "" {
		s.denyLogin(w, r, tenant)
		return
	}
	s.issue(w, r, tenant, `t.oidc_issuer=$2 AND p.issuer=$2 AND p.subject=$3`, id.Issuer, id.Subject)
}
