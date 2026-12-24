package files

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func configure(t *testing.T, v map[string]any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHARLOTTE_ATTACHMENTS", string(raw))
}

func realDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func roundTrip(t *testing.T, s Store) {
	t.Helper()
	for _, body := range []string{"first", "second"} {
		if err := s.Put(t.Context(), "key", []byte(body)); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Get(t.Context(), "key"); err != nil || string(got) != body {
			t.Fatalf("got %q, %v", got, err)
		}
	}
	for range 2 {
		if err := s.Delete(t.Context(), "key"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Get(t.Context(), "key"); err == nil {
		t.Fatal("read a deleted file")
	}
	for _, key := range []string{"", ".", "..", "../key", "a/b", "/key", ".hidden", "a\x00"} {
		if s.Put(t.Context(), key, nil) == nil || s.Delete(t.Context(), key) == nil {
			t.Errorf("accepted key %q", key)
		}
		if _, err := s.Get(t.Context(), key); err == nil {
			t.Errorf("read key %q", key)
		}
	}
}

func TestDisk(t *testing.T) {
	dir := realDir(t)
	configure(t, map[string]any{"store": "file", "path": dir, "scanner": "format-only"})
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, s)
	if err := s.Put(t.Context(), "private", []byte("x")); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("leftover files: %v, %v", entries, err)
	}
	if info, err := entries[0].Info(); err != nil || info.Mode() != 0o600 {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}
	outside := filepath.Join(realDir(t), "outside")
	if os.WriteFile(outside, []byte("outside"), 0o600) != nil || os.Symlink(outside, filepath.Join(dir, "link")) != nil {
		t.Fatal("cannot prepare link")
	}
	if _, err := s.Get(t.Context(), "link"); err == nil {
		t.Fatal("followed a link out of the directory")
	}
}

func TestTidy(t *testing.T) {
	dir := realDir(t)
	old := time.Now().Add(-2 * time.Hour)
	stale, recent := "."+strings.Repeat("A", 26), "."+strings.Repeat("B", 26)
	for _, name := range []string{stale, ".hidden", "kept"} {
		if err := errors.Join(os.WriteFile(filepath.Join(dir, name), nil, 0o600), os.Chtimes(filepath.Join(dir, name), old, old)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, recent), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := disk(dir).Tidy(t.Context(), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, stale)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale temporary file: %v", err)
	}
	for _, name := range []string{recent, ".hidden", "kept"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
}

func TestConfig(t *testing.T) {
	dir := realDir(t)
	link := filepath.Join(realDir(t), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	s3 := func(endpoint string) map[string]any {
		return map[string]any{"store": "s3", "endpoint": endpoint, "bucket": "synthetic", "region": "test-1",
			"accessKey": "synthetic", "secretKey": "synthetic", "scanner": map[string]string{"clamd": "127.0.0.1:3310"}}
	}
	for _, endpoint := range []string{"https://storage.example", "http://127.0.0.1:9000"} {
		configure(t, s3(endpoint))
		if _, err := Open(); err != nil {
			t.Errorf("rejected %s", endpoint)
		}
	}
	for name, v := range map[string]map[string]any{
		"missing scanner":  {"store": "file", "path": dir},
		"unknown scanner":  {"store": "file", "path": dir, "scanner": "none"},
		"scanner address":  {"store": "file", "path": dir, "scanner": map[string]string{"clamd": "localhost"}},
		"relative path":    {"store": "file", "path": "files", "scanner": "format-only"},
		"missing path":     {"store": "file", "path": dir + "/missing", "scanner": "format-only"},
		"linked path":      {"store": "file", "path": link, "scanner": "format-only"},
		"mixed stores":     {"store": "file", "path": dir, "bucket": "synthetic", "scanner": "format-only"},
		"unknown field":    {"store": "file", "path": dir, "scanner": "format-only", "extra": true},
		"plain remote s3":  s3("http://storage.example"),
		"s3 with a prefix": s3("https://storage.example/prefix"),
	} {
		configure(t, v)
		if _, err := Open(); err != ErrNotConfigured {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := OpenScanner(); err != ErrNotConfigured {
			t.Errorf("%s scanner: %v", name, err)
		}
	}
	t.Setenv("CHARLOTTE_ATTACHMENTS", "")
	if _, err := Open(); err != ErrNotConfigured {
		t.Errorf("unset: %v", err)
	}
}

// The published "GET Object" example of AWS Signature Version 4. The access key
// ID is not part of the signature, so a synthetic one gives the same result.
func TestSignature(t *testing.T) {
	s := &s3{region: "us-east-1", accessKey: "synthetic", secretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	req, err := http.NewRequest("GET", "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-9")
	s.sign(req, nil, time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	const want = "AWS4-HMAC-SHA256 Credential=synthetic/20130524/us-east-1/s3/aws4_request," +
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date," +
		"Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("got %s", got)
	}
}

func TestS3(t *testing.T) {
	blobs := map[string][]byte{}
	redirect := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if redirect && !strings.HasPrefix(r.URL.Path, "/elsewhere") {
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
			return
		}
		body, _ := io.ReadAll(r.Body)
		// Sign the request again as received, so a tampered header or body differs.
		copied, _ := http.NewRequest(r.Method, "http://"+r.Host+r.URL.Path, nil)
		stamp, err := time.Parse("20060102T150405Z", r.Header.Get("X-Amz-Date"))
		(&s3{region: "test-1", accessKey: "synthetic", secretKey: "synthetic"}).sign(copied, body, stamp)
		if err != nil || !strings.HasPrefix(r.URL.Path, "/synthetic/") || copied.Header.Get("Authorization") != r.Header.Get("Authorization") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(403)
			return
		}
		switch r.Method {
		case "PUT":
			blobs[r.URL.Path] = body
		case "DELETE":
			delete(blobs, r.URL.Path)
			w.WriteHeader(204)
		default:
			if blobs[r.URL.Path] == nil {
				w.WriteHeader(404)
			}
			w.Write(blobs[r.URL.Path])
		}
	}))
	defer server.Close()
	configure(t, map[string]any{"store": "s3", "endpoint": server.URL, "bucket": "synthetic", "region": "test-1",
		"accessKey": "synthetic", "secretKey": "synthetic", "scanner": "format-only"})
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, s)
	redirect = true
	if s.Put(t.Context(), "key", []byte("x")) == nil {
		t.Fatal("followed a redirect")
	}
}

func TestClamd(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	replies := make(chan string, 1)
	received := make(chan []byte, 1)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			command := make([]byte, 10)
			io.ReadFull(conn, command)
			var body []byte
			for {
				var n uint32
				if binary.Read(conn, binary.BigEndian, &n) != nil || n == 0 {
					break
				}
				part := make([]byte, n)
				io.ReadFull(conn, part)
				body = append(body, part...)
			}
			received <- append(command, body...)
			io.WriteString(conn, <-replies)
			conn.Close()
		}
	}()
	body := bytes.Repeat([]byte("synthetic "), 20000)
	for _, c := range []struct {
		reply     string
		clean, ok bool
	}{
		{"stream: OK\x00", true, true},
		{"stream: Synthetic.Test FOUND\x00", false, true},
		{"INSTREAM size limit exceeded. ERROR\x00", false, false},
		{"", false, false},
	} {
		replies <- c.reply
		clean, err := clamd(listener.Addr().String()).Clean(t.Context(), body)
		if clean != c.clean || (err == nil) != c.ok {
			t.Errorf("%q: %v, %v", c.reply, clean, err)
		}
		if got := <-received; !bytes.Equal(got, append([]byte("zINSTREAM\x00"), body...)) {
			t.Errorf("%q: scanner received %d bytes", c.reply, len(got))
		}
	}
	listener.Close()
	if clean, err := clamd(listener.Addr().String()).Clean(t.Context(), body); clean || err == nil {
		t.Error("unreachable scanner reported a result")
	}
}
