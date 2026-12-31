package notify

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"charlotte/internal/sites"
)

// mailServer answers one connection and returns the commands it saw. Commands
// received before TLS are prefixed with "plain ".
func mailServer(t *testing.T, implicit, startTLS bool) (addr string, seen chan []string) {
	t.Helper()
	web := httptest.NewUnstartedServer(nil)
	web.StartTLS()
	t.Cleanup(web.Close)
	pool := x509.NewCertPool()
	pool.AddCert(web.Certificate())
	roots = pool
	t.Cleanup(func() { roots = nil })
	secure := &tls.Config{Certificates: web.TLS.Certificates}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	seen = make(chan []string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		prefix := "plain "
		if implicit {
			conn, prefix = tls.Server(conn, secure), ""
		}
		var commands []string
		defer func() { seen <- commands }()
		in := bufio.NewScanner(conn)
		fmt.Fprint(conn, "220 synthetic\r\n")
		for in.Scan() {
			commands = append(commands, prefix+in.Text())
			switch verb, _, _ := strings.Cut(in.Text(), " "); verb {
			case "EHLO":
				fmt.Fprint(conn, "250-synthetic\r\n")
				if startTLS && prefix != "" {
					fmt.Fprint(conn, "250-STARTTLS\r\n")
				}
				fmt.Fprint(conn, "250 AUTH PLAIN\r\n")
			case "STARTTLS":
				fmt.Fprint(conn, "220 go\r\n")
				conn, prefix = tls.Server(conn, secure), ""
				in = bufio.NewScanner(conn)
			case "AUTH":
				fmt.Fprint(conn, "235 ok\r\n")
			case "DATA":
				fmt.Fprint(conn, "354 go\r\n")
				for in.Scan() && in.Text() != "." {
				}
				fmt.Fprint(conn, "250 ok\r\n")
			case "QUIT":
				fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()
	return listener.Addr().String(), seen
}

func mailDelivery(endpoint string) Delivery {
	return Delivery{ID: "d-1", Message: Message{Title: "CS-000001 已指派給您", address: "bob@example.test"},
		site: sites.Site{Kind: sites.Email, Endpoint: endpoint, From: "desk@example.test", Credential: "desk:synthetic"}}
}

func TestMailTLS(t *testing.T) {
	for _, scheme := range []string{"smtps", "submission"} {
		addr, seen := mailServer(t, scheme == "smtps", scheme == "submission")
		if got := mailDelivery(scheme + "://" + addr).Send(t.Context()); got != Delivered {
			t.Fatalf("%s: %s", scheme, got)
		}
		commands := strings.Join(<-seen, "\n")
		if !strings.Contains(commands, "\nAUTH PLAIN") || strings.Contains(commands, "plain AUTH") || strings.Contains(commands, "plain MAIL") {
			t.Fatalf("%s: %s", scheme, commands)
		}
	}
	// A server that offers no STARTTLS learns neither the credential nor the recipient.
	addr, seen := mailServer(t, false, false)
	if got := mailDelivery("submission://" + addr).Send(t.Context()); got != TLSRequired {
		t.Fatalf("without STARTTLS: %s", got)
	}
	if commands := <-seen; len(commands) != 1 || !strings.HasPrefix(commands[0], "plain EHLO") {
		t.Fatalf("sent in clear: %q", commands)
	}
	addr, _ = mailServer(t, true, false)
	roots = x509.NewCertPool()
	if got := mailDelivery("smtps://" + addr).Send(t.Context()); got != Unreachable {
		t.Fatalf("untrusted certificate: %s", got)
	}
}

func TestSendIsBounded(t *testing.T) {
	limit := sendLimit
	sendLimit = 100 * time.Millisecond
	t.Cleanup(func() { sendLimit = limit })
	// Accepts connections in the kernel but never answers.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	addr := listener.Addr().String()
	hook := Delivery{site: sites.Site{Kind: sites.Webhook, Endpoint: "http://" + addr, Credential: "synthetic"}}
	for _, d := range []Delivery{hook, mailDelivery("smtp://" + addr), mailDelivery("smtps://" + addr)} {
		began := time.Now()
		if got := d.Send(t.Context()); got != Timeout || time.Since(began) > 3*time.Second {
			t.Errorf("%s: %s after %v", d.site.Endpoint, got, time.Since(began))
		}
	}
	listener.Close()
	if got := hook.Send(t.Context()); got != Unreachable {
		t.Errorf("closed port: %s", got)
	}
}

func TestWebhookRedirect(t *testing.T) {
	followed := false
	mux := http.NewServeMux()
	mux.Handle("/", http.RedirectHandler("/elsewhere", http.StatusTemporaryRedirect))
	mux.HandleFunc("/elsewhere", func(http.ResponseWriter, *http.Request) { followed = true })
	server := httptest.NewServer(mux)
	defer server.Close()
	d := Delivery{site: sites.Site{Kind: sites.Webhook, Endpoint: server.URL, Credential: "synthetic"}}
	if got := d.Send(t.Context()); got != Rejected || followed {
		t.Fatalf("redirect: %s, followed %v", got, followed)
	}
}

func TestTitlesKeepTheirWords(t *testing.T) {
	for want, e := range map[string]event{
		"CS-000007 已指派給您":     {kind: "case_assigned", number: 7},
		"CS-000007 首次回應已逾期":   {kind: "deadline_overdue", clock: "first", number: 7},
		"CS-1000000 處理期限即將到期": {kind: "deadline_soon", clock: "resolution", number: 1000000},
	} {
		if got := e.title(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if p := Title("fault_page", "7", 7); p.Code != "" {
		t.Errorf("an on-call page got a code: %+v", p)
	}
}
