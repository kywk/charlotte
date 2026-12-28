package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"charlotte/internal/sites"
)

// sendLimit bounds one attempt, from the first dial to the last reply.
var sendLimit = 15 * time.Second

// Nil means the system roots. Tests replace it.
var roots *x509.CertPool

// Outcome is a fixed code. It never carries text from the destination.
type Outcome string

const (
	Delivered      Outcome = "delivered"
	Timeout        Outcome = "timeout"
	Unreachable    Outcome = "unreachable"
	Unavailable    Outcome = "unavailable"
	Rejected       Outcome = "rejected"
	TLSRequired    Outcome = "tls_required"
	NoAddress      Outcome = "no_address"
	InvalidAddress Outcome = "invalid_address"
)

// Temporary reports whether sending again later may succeed.
func (o Outcome) Temporary() bool { return o == Timeout || o == Unreachable || o == Unavailable }

// Message is everything a destination learns about a notice.
type Message struct {
	EventID     string    `json:"id"`
	Kind        string    `json:"kind"`
	CaseID      string    `json:"caseId"`
	CaseNumber  string    `json:"caseNumber"`
	RecipientID string    `json:"recipientId"`
	Title       string    `json:"title"`
	At          time.Time `json:"at"`
	address     string
}

// Unsendable returns why a delivery cannot be sent at all, or an empty outcome.
func (d Delivery) Unsendable() Outcome {
	if d.site.Kind != sites.Email {
		return ""
	}
	if d.address == "" {
		return NoAddress
	}
	// Requiring the bare form also keeps line breaks and extra recipients out of the headers.
	a, err := mail.ParseAddress(d.address)
	if err != nil || a.Address != d.address || strings.ContainsFunc(d.address, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return InvalidAddress
	}
	return ""
}

// Send makes one attempt. The caller must have loaded the delivery just before.
func (d Delivery) Send(ctx context.Context) Outcome {
	ctx, cancel := context.WithTimeout(ctx, sendLimit)
	defer cancel()
	send := d.webhook
	if d.site.Kind == sites.Email {
		send = d.email
	}
	outcome := send(ctx)
	if outcome == Unreachable && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Timeout
	}
	return outcome
}

func (d Delivery) webhook(ctx context.Context) Outcome {
	m := d.Message
	m.At = m.At.UTC()
	body, err := json.Marshal(m)
	if err != nil {
		return Rejected
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.site.Endpoint, bytes.NewReader(body))
	if err != nil {
		return Rejected
	}
	at := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(d.site.Credential))
	mac.Write([]byte(at + "."))
	mac.Write(body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Charlotte-Event-ID", d.EventID)
	req.Header.Set("X-Charlotte-Timestamp", at)
	req.Header.Set("X-Charlotte-Signature", "v1="+hex.EncodeToString(mac.Sum(nil)))
	res, err := sites.Client().Do(req)
	if err != nil {
		return Unreachable
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	res.Body.Close()
	switch code := res.StatusCode; {
	case code >= 200 && code < 300:
		return Delivered
	case code == 408 || code == 425 || code == 429 || code >= 500:
		return Unavailable
	}
	return Rejected
}

func (d Delivery) email(ctx context.Context) Outcome {
	u, err := url.Parse(d.site.Endpoint)
	if err != nil {
		return Rejected
	}
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return Unreachable
	}
	defer conn.Close()
	// net/smtp takes no context, so the connection itself has to end with it.
	// TLS replaces conn below, while the callback may already run. A deadline on
	// the connection could pass just before ctx does and hide the timeout.
	raw := conn
	defer context.AfterFunc(ctx, func() { raw.Close() })()
	secure := &tls.Config{ServerName: u.Hostname(), RootCAs: roots}
	if u.Scheme == "smtps" {
		conn = tls.Client(conn, secure)
	}
	c, err := smtp.NewClient(conn, u.Hostname())
	if err != nil {
		return refused(err)
	}
	if err := c.Hello("localhost"); err != nil {
		return refused(err)
	}
	if u.Scheme == "submission" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return TLSRequired
		}
		if err := c.StartTLS(secure); err != nil {
			return refused(err)
		}
	}
	if d.site.Credential != "" {
		user, password, ok := strings.Cut(d.site.Credential, ":")
		if !ok {
			return Rejected
		}
		if err := c.Auth(smtp.PlainAuth("", user, password, u.Hostname())); err != nil {
			return refused(err)
		}
	}
	if err := c.Mail(d.site.From); err != nil {
		return refused(err)
	}
	if err := c.Rcpt(d.address); err != nil {
		return refused(err)
	}
	w, err := c.Data()
	if err != nil {
		return refused(err)
	}
	if _, err := w.Write(d.mime()); err != nil {
		return refused(err)
	}
	if err := w.Close(); err != nil {
		return refused(err)
	}
	// The server has accepted the message, so a failed goodbye changes nothing.
	c.Quit()
	return Delivered
}

func refused(err error) Outcome {
	var reply *textproto.Error
	if !errors.As(err, &reply) {
		return Unreachable
	}
	if reply.Code >= 400 && reply.Code < 500 {
		return Unavailable
	}
	return Rejected
}

// mime depends only on the delivery, so a repeated attempt is the same message.
func (d Delivery) mime() []byte {
	text := d.Title + "\r\n"
	if link := caseLink(d.CaseID); link != "" {
		text += "\r\n" + link + "\r\n"
	}
	_, domain, _ := strings.Cut(d.site.From, "@")
	var b bytes.Buffer
	for _, h := range [][2]string{
		{"From", "<" + d.site.From + ">"},
		{"To", "<" + d.address + ">"},
		{"Subject", mime.BEncoding.Encode("utf-8", d.Title)},
		{"Date", d.At.UTC().Format(time.RFC1123Z)},
		{"Message-ID", "<" + d.ID + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "base64"},
	} {
		fmt.Fprintf(&b, "%s: %s\r\n", h[0], h[1])
	}
	b.WriteString("\r\n")
	for encoded := base64.StdEncoding.EncodeToString([]byte(text)); encoded != ""; {
		n := min(76, len(encoded))
		b.WriteString(encoded[:n] + "\r\n")
		encoded = encoded[n:]
	}
	return b.Bytes()
}

// A worker does not validate the origin at startup, so an unusable one is left out.
func caseLink(id string) string {
	u, err := url.Parse(os.Getenv("CHARLOTTE_ORIGIN"))
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/cases/" + url.PathEscape(id)
}
