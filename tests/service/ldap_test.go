//go:build integration

package service

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	ber "github.com/go-asn1-ber/asn1-ber"
	"github.com/go-ldap/ldap/v3"
)

func ldapDirectory(t *testing.T, password string) (string, string) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(t, err)
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	must(t, err)
	ca := filepath.Join(t.TempDir(), "ldap.pem")
	must(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600))
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	})
	must(t, err)
	done := make(chan struct{})
	t.Cleanup(func() { listener.Close(); <-done })
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			serveLDAPBind(conn, password)
		}
	}()
	return "ldaps://" + listener.Addr().String(), ca
}

func serveLDAPBind(conn net.Conn, password string) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	msg, err := ber.ReadPacket(conn)
	if err != nil || len(msg.Children) != 2 {
		return
	}
	bind := msg.Children[1]
	if bind.ClassType != ber.ClassApplication || bind.Tag != ldap.ApplicationBindRequest || len(bind.Children) != 3 {
		return
	}
	fields := bind.Children
	if fields[0].Value != int64(3) || fields[2].ClassType != ber.ClassContext || fields[2].Tag != 0 {
		return
	}
	code := ldap.LDAPResultInvalidCredentials
	if fields[1].Value == `uid=alex\,qa,dc=example,dc=test` && fields[2].Data.String() == password {
		code = ldap.LDAPResultSuccess
	}
	reply := ber.NewSequence("LDAPMessage")
	reply.AppendChild(msg.Children[0])
	result := ber.Encode(ber.ClassApplication, ber.TypeConstructed, ldap.ApplicationBindResponse, nil, "BindResponse")
	result.AppendChild(ber.NewInteger(ber.ClassUniversal, ber.TypePrimitive, ber.TagEnumerated, code, "resultCode"))
	for _, name := range []string{"matchedDN", "diagnosticMessage"} {
		result.AppendChild(ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, "", name))
	}
	reply.AppendChild(result)
	if _, err := conn.Write(reply.Bytes()); err == nil {
		// Let the client finish processing the response before closing TLS.
		io.Copy(io.Discard, conn)
	}
}

func TestLDAPLogin(t *testing.T) {
	password := rand.Text()
	issuer, ca := ldapDirectory(t, password)
	db := database(t)
	ctx := t.Context()
	_, err := db.Exec(ctx, `INSERT INTO tenants(id) VALUES ('ldap-a'),('ldap-b'),('ldap-off')`)
	must(t, err)
	_, err = db.Exec(ctx, `INSERT INTO principals(id,display_name,issuer,subject) VALUES
 ('ldap-user','alex,qa',$1,'alex,qa'),('ldap-other','alex,qa',$1,'other')`, issuer)
	must(t, err)
	_, err = db.Exec(ctx, `
 INSERT INTO directory(tenant_id,principal_id) VALUES
 ('ldap-a','ldap-user'),('ldap-b','ldap-other'),('ldap-off','ldap-user');
 INSERT INTO memberships(tenant_id,id,principal_id,active)
 SELECT tenant_id,'m1',principal_id,true FROM directory WHERE tenant_id IN ('ldap-a','ldap-b','ldap-off');
 INSERT INTO member_roles VALUES ('ldap-a','m1','support');`)
	must(t, err)
	launch := func(file string) client {
		base, _ := start(t, "api", 200, "CHARLOTTE_ORIGIN=http://127.0.0.1", "CHARLOTTE_LDAP_URL="+issuer,
			"CHARLOTTE_LDAP_BASE_DN=dc=example,dc=test", "CHARLOTTE_LDAP_TENANTS=ldap-a,ldap-b", "CHARLOTTE_LDAP_CA_FILE="+file)
		return browser(t, base)
	}
	input := func(tenant, pw string) map[string]string {
		return map[string]string{"tenant": tenant, "username": "alex,qa", "password": pw}
	}
	good := input("ldap-a", password)
	launch("").request("POST", "/auth/ldap", 503, good)
	c := launch(ca)
	c.request("POST", "/auth/ldap", 403, good, "X-Charlotte-CSRF", "")
	c.request("POST", "/auth/ldap", 400, input("ldap-a", ""))
	c.request("POST", "/auth/ldap", 401, input("ldap-a", "wrong"))
	c.request("POST", "/auth/ldap", 401, input("ldap-off", password))
	c.request("POST", "/auth/ldap", 401, input("ldap-b", password))
	c.request("GET", "/me", 401, nil)
	session := c.request("POST", "/auth/ldap", 200, good)
	if session.UserID != "ldap-user" || session.TenantID != "ldap-a" || len(session.Roles) != 1 || session.Roles[0] != "support" {
		t.Fatal("wrong LDAP session")
	}
	c.request("GET", "/me", 200, nil)
	c.request("POST", "/auth/logout", 204, nil)
	c.request("GET", "/me", 401, nil)
	c.request("POST", "/auth/ldap", 200, good)
	_, err = db.Exec(ctx, `UPDATE memberships SET active=false,version=version+1 WHERE tenant_id='ldap-a'`)
	must(t, err)
	c.request("GET", "/me", 401, nil)
	c.request("POST", "/auth/ldap", 401, good)
}
