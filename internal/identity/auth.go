package identity

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type Server struct {
	DB        *pgxpool.Pool
	secure    bool
	oidc      *oidcLogin
	ldap      *ldapLogin
	dummyHash string
}

type Session struct {
	UserID      string   `json:"userId"`
	TenantID    string   `json:"tenantId"`
	Roles       []string `json:"roles"`
	TeamIDs     []string `json:"teamIds"`
	Permissions []string `json:"permissions"`
}

type Actor struct {
	Session
	MemberID string
	Version  int64
}

func Register(mux *http.ServeMux, db *pgxpool.Pool) error {
	dummy, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	s := &Server{DB: db, secure: true, dummyHash: string(dummy)}
	if err := s.configureOIDC(); err != nil {
		return err
	}
	if err := s.configureLDAP(); err != nil {
		return err
	}
	mux.HandleFunc("POST /api/v1/auth/ldap", s.loginLDAP)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.HandleFunc("GET /api/v1/auth/oidc/start", s.startOIDC)
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", s.finishOIDC)
	mux.HandleFunc("GET /api/v1/me", func(w http.ResponseWriter, r *http.Request) {
		if a, ok := s.authenticated(w, r); ok {
			respond(w, 200, a.Session)
		}
	})
	s.registerMembers(mux)
	return nil
}

func problem(w http.ResponseWriter, status int, code string) {
	id := w.Header().Get("X-Request-ID")
	if id == "" {
		id = rand.Text()
		w.Header().Set("X-Request-ID", id)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	respond(w, status, map[string]any{"status": status, "title": http.StatusText(status), "code": code, "requestId": id})
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Cache-Control", "no-store")
	if status == 204 {
		w.WriteHeader(status)
		return
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		problem(w, 400, "invalid_content_type")
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil || !utf8.Valid(body) || !validObject(body, v) {
		problem(w, 400, "invalid_json")
		return false
	}
	return true
}

// Login and member inputs are flat objects. Reject duplicate and case-folded
// field names before encoding/json can silently merge them.
func validObject(body []byte, v any) bool {
	d := json.NewDecoder(bytes.NewReader(body))
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return false
	}
	fields := map[string]bool{}
	for _, f := range reflect.VisibleFields(reflect.TypeOf(v).Elem()) {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" {
			name = f.Name
		}
		if f.IsExported() && name != "-" {
			fields[name] = true
		}
	}
	for d.More() {
		k, err := d.Token()
		if err != nil || !fields[k.(string)] {
			return false
		}
		delete(fields, k.(string))
		var raw json.RawMessage
		if d.Decode(&raw) != nil || string(raw) == "null" {
			return false
		}
	}
	return json.Unmarshal(body, v) == nil
}

const sessionCookie = "charlotte_session"

func (s *Server) cookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Secure: s.secure, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
}

func credentialDigest(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

func csrfOK(w http.ResponseWriter, r *http.Request) bool {
	if h := r.Header.Values("X-Charlotte-CSRF"); len(h) != 1 || h[0] != "1" {
		problem(w, 403, "csrf_required")
		return false
	}
	return true
}

type loginInput struct {
	Tenant   string `json:"tenant"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (in *loginInput) valid(w http.ResponseWriter, r *http.Request) bool {
	if !csrfOK(w, r) || !decode(w, r, in) {
		return false
	}
	if !identifier.MatchString(in.Tenant) || in.Username == "" || in.Password == "" {
		problem(w, 400, "invalid_login")
		return false
	}
	return true
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in loginInput
	if !in.valid(w, r) {
		return
	}
	var hash string
	err := s.DB.QueryRow(r.Context(), `SELECT password_hash FROM directory d JOIN tenants t ON t.id=d.tenant_id
 WHERE t.local_enabled AND d.tenant_id=$1 AND username=$2`, in.Tenant, in.Username).Scan(&hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		problem(w, 503, "unavailable")
		return
	}
	if err != nil {
		// Keep the password comparison cost for unknown users.
		hash = s.dummyHash
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil || err != nil || len(in.Password) > 72 {
		s.denyLogin(w, r, in.Tenant)
		return
	}
	s.issue(w, r, in.Tenant, `t.local_enabled AND d.username=$2 AND d.password_hash=$3`, in.Username, hash)
}

func (s *Server) denyLogin(w http.ResponseWriter, r *http.Request, tenant string) {
	_, err := s.DB.Exec(r.Context(), `INSERT INTO audit_events(tenant_id,action,result)
 SELECT id,'login','denied' FROM tenants WHERE id=$1`, tenant)
	if err != nil {
		problem(w, 503, "unavailable")
		return
	}
	problem(w, 401, "invalid_credentials")
}

const actorSQL = `SELECT m.tenant_id,m.id,m.principal_id,m.version,
 ARRAY(SELECT role_id FROM member_roles WHERE tenant_id=m.tenant_id AND member_id=m.id ORDER BY role_id),
 ARRAY(SELECT team_id FROM member_teams WHERE tenant_id=m.tenant_id AND member_id=m.id ORDER BY team_id)`

func scanActor(row pgx.Row, bearer bool) (Actor, error) {
	var a Actor
	var scopes []string
	err := row.Scan(&a.TenantID, &a.MemberID, &a.UserID, &a.Version, &a.Roles, &a.TeamIDs, &scopes)
	a.Permissions = permissions(a.Roles, scopes, bearer)
	return a, err
}

func permissions(roles, scopes []string, bearer bool) []string {
	grants := []string{}
	for _, role := range roles {
		var grant string
		switch role {
		case "admin":
			grant = "members:manage"
			if !bearer || slices.Contains(scopes, "sources:manage") {
				grants = append(grants, "sources:manage")
			}
			if !bearer || slices.Contains(scopes, "audit:read") {
				grants = append(grants, "audit:read")
			}
		case "reviewer":
			grant = "knowledge:review"
		case "support", "support_lead", "engineer", "engineering_lead":
			grant = "cases:read"
			if (role == "engineer" || role == "engineering_lead") && (!bearer || slices.Contains(scopes, "evidence:read")) && !slices.Contains(grants, "evidence:read") {
				grants = append(grants, "evidence:read")
			}
			if (!bearer || slices.Contains(scopes, "cases:write")) && !slices.Contains(grants, "cases:write") {
				grants = append(grants, "cases:write")
			}
			lead := role == "support_lead" || role == "engineering_lead"
			if lead && (!bearer || slices.Contains(scopes, "metrics:read")) && !slices.Contains(grants, "metrics:read") {
				grants = append(grants, "metrics:read")
			}
			// Names a purpose, so only a token issued for it carries the grant.
			if bearer && slices.Contains(scopes, "mcp:read") && !slices.Contains(grants, "mcp:read") {
				grants = append(grants, "mcp:read")
			}
		default:
			continue
		}
		if (!bearer || slices.Contains(scopes, grant)) && !slices.Contains(grants, grant) {
			grants = append(grants, grant)
		}
	}
	return grants
}

const sessionLife = 8 * time.Hour

// Recheck the credential binding and lock the membership until the session
// and its audit entry commit. The predicate is a constant at each call site.
func (s *Server) issue(w http.ResponseWriter, r *http.Request, tenant, predicate, x, y string) {
	ctx := r.Context()
	raw := rand.Text()
	var a Actor
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var err error
		a, err = scanActor(tx.QueryRow(ctx, actorSQL+`, '{}'::text[]
 FROM memberships m JOIN directory d USING(tenant_id,principal_id)
 JOIN principals p ON p.id=m.principal_id JOIN tenants t ON t.id=m.tenant_id
 WHERE m.active AND m.tenant_id=$1 AND `+predicate+` FOR SHARE OF m,d,p,t`, tenant, x, y), false)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO sessions(digest,tenant_id,member_id,version,expires_at)
 VALUES($1,$2,$3,$4,now()+$5 * interval '1 second')`, credentialDigest(raw), tenant, a.MemberID, a.Version, sessionLife.Seconds())
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_events(tenant_id,principal_id,action,result) VALUES($1,$2,'login','success')`, tenant, a.UserID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.denyLogin(w, r, tenant)
		return
	}
	if err != nil {
		problem(w, 503, "unavailable")
		return
	}
	s.cookie(w, sessionCookie, raw, int(sessionLife.Seconds()))
	respond(w, 200, a.Session)
}

func credential(r *http.Request) (raw string, bearer bool) {
	if h := r.Header.Values("Authorization"); len(h) > 0 {
		scheme, token, ok := strings.Cut(h[0], " ")
		if len(h) != 1 || !ok || !strings.EqualFold(scheme, "Bearer") || strings.ContainsAny(token, " \t,") {
			return "", true
		}
		return token, true
	}
	if cookies := r.CookiesNamed(sessionCookie); len(cookies) == 1 {
		return cookies[0].Value, false
	}
	return "", false
}

func (s *Server) authenticated(w http.ResponseWriter, r *http.Request) (Actor, bool) {
	raw, bearer := credential(r)
	if raw == "" {
		problem(w, 401, "unauthenticated")
		return Actor{}, false
	}
	source := `, '{}'::text[] FROM sessions c`
	if bearer {
		source = `, c.scopes FROM access_tokens c`
	} else if r.Method != "GET" && r.Method != "HEAD" && !csrfOK(w, r) {
		return Actor{}, false
	}
	a, err := scanActor(s.DB.QueryRow(r.Context(), actorSQL+source+`
 JOIN memberships m ON m.tenant_id=c.tenant_id AND m.id=c.member_id AND m.version=c.version
 WHERE m.active AND c.digest=$1 AND c.expires_at>now()`, credentialDigest(raw)), bearer)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 401, "unauthenticated")
		return Actor{}, false
	}
	if err != nil {
		problem(w, 503, "unavailable")
		return Actor{}, false
	}
	return a, true
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	a, ok := s.authenticated(w, r)
	if !ok {
		return
	}
	raw, bearer := credential(r)
	table := "sessions"
	if bearer {
		table = "access_tokens"
	}
	_, err := s.DB.Exec(r.Context(), `WITH revoked AS (DELETE FROM `+table+` WHERE digest=$1 AND tenant_id=$2 AND member_id=$3 RETURNING tenant_id)
 INSERT INTO audit_events(tenant_id,principal_id,action,result) SELECT tenant_id,$4,'logout','success' FROM revoked`, credentialDigest(raw), a.TenantID, a.MemberID, a.UserID)
	if err != nil {
		problem(w, 503, "unavailable")
		return
	}
	if !bearer {
		s.cookie(w, sessionCookie, "", -1)
	}
	respond(w, 204, nil)
}
