package identity

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"
)

type ldapLogin struct {
	issuer, address, baseDN string
	tenants                 map[string]bool
	dialer                  tls.Dialer
}

func (s *Server) configureLDAP() error {
	issuer := os.Getenv("CHARLOTTE_LDAP_URL")
	base := os.Getenv("CHARLOTTE_LDAP_BASE_DN")
	allowed := os.Getenv("CHARLOTTE_LDAP_TENANTS")
	ca := os.Getenv("CHARLOTTE_LDAP_CA_FILE")
	if issuer == "" && base == "" && allowed == "" && ca == "" {
		return nil
	}
	u, err := url.Parse(issuer)
	if err != nil || u.Scheme != "ldaps" || u.Hostname() == "" || u.User != nil || u.Path != "" || strings.ContainsAny(issuer, "?#") || strings.HasSuffix(u.Host, ":") {
		return errors.New("invalid CHARLOTTE_LDAP_URL")
	}
	port := u.Port()
	if port == "" {
		port = "636"
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return errors.New("invalid LDAP port")
	}
	if dn, err := ldap.ParseDN(base); err != nil || len(dn.RDNs) == 0 {
		return errors.New("invalid CHARLOTTE_LDAP_BASE_DN")
	}
	tenants := map[string]bool{}
	for _, id := range strings.Split(allowed, ",") {
		id = strings.TrimSpace(id)
		if !identifier.MatchString(id) {
			return errors.New("invalid CHARLOTTE_LDAP_TENANTS")
		}
		tenants[id] = true
	}
	cfg := &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}
	if ca != "" {
		pem, err := os.ReadFile(ca)
		cfg.RootCAs = x509.NewCertPool()
		if err != nil || !cfg.RootCAs.AppendCertsFromPEM(pem) {
			return errors.New("invalid CHARLOTTE_LDAP_CA_FILE")
		}
	}
	s.ldap = &ldapLogin{issuer: issuer, address: net.JoinHostPort(u.Hostname(), port), baseDN: base, tenants: tenants, dialer: tls.Dialer{Config: cfg}}
	return nil
}

func (l *ldapLogin) bind(ctx context.Context, username, password string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := l.dialer.DialContext(ctx, "tcp", l.address)
	if err != nil {
		return err
	}
	// DialContext stops tracking the context after the TLS handshake.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return err
	}
	client := ldap.NewConn(conn, true)
	client.Start()
	defer client.Close()
	return client.Bind("uid="+ldap.EscapeDN(username)+","+l.baseDN, password)
}

func (s *Server) loginLDAP(w http.ResponseWriter, r *http.Request) {
	var in loginInput
	if !in.valid(w, r) {
		return
	}
	if s.ldap == nil || !s.ldap.tenants[in.Tenant] || strings.ContainsRune(in.Username, 0) {
		s.denyLogin(w, r, in.Tenant)
		return
	}
	if err := s.ldap.bind(r.Context(), in.Username, in.Password); err != nil {
		if ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials) {
			s.denyLogin(w, r, in.Tenant)
		} else {
			problem(w, 503, "unavailable")
		}
		return
	}
	s.issue(w, r, in.Tenant, `p.issuer=$2 AND p.subject=$3`, s.ldap.issuer, in.Username)
}
