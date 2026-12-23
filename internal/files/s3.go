package files

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"charlotte/internal/investigation"
	"charlotte/internal/sites"
)

var (
	bucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	regionPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
	accessPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
)

type s3 struct {
	base                         string
	region, accessKey, secretKey string
}

func newS3(c config) (Store, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil || !investigation.ValidEndpoint(c.Endpoint) || strings.Trim(u.Path, "/") != "" ||
		!bucketPattern.MatchString(c.Bucket) || strings.Contains(c.Bucket, "..") ||
		!regionPattern.MatchString(c.Region) || !accessPattern.MatchString(c.AccessKey) || c.SecretKey == "" {
		return nil, ErrNotConfigured
	}
	return &s3{u.Scheme + "://" + u.Host + "/" + c.Bucket + "/", c.Region, c.AccessKey, c.SecretKey}, nil
}

func (s *s3) call(ctx context.Context, method, key string, body []byte, want ...int) ([]byte, error) {
	if !keyPattern.MatchString(key) {
		return nil, errStore
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, s.base+key, bytes.NewReader(body))
	if err != nil {
		return nil, errStore
	}
	s.sign(req, body, time.Now())
	res, err := sites.Client().Do(req)
	if err != nil {
		return nil, errStore
	}
	defer res.Body.Close()
	if !slices.Contains(want, res.StatusCode) {
		return nil, errStore
	}
	if method != http.MethodGet {
		return nil, nil
	}
	return readBounded(res.Body)
}

func (s *s3) Put(ctx context.Context, key string, body []byte) error {
	_, err := s.call(ctx, http.MethodPut, key, body, 200)
	return err
}

func (s *s3) Get(ctx context.Context, key string) ([]byte, error) {
	return s.call(ctx, http.MethodGet, key, nil, 200)
}

func (s *s3) Delete(ctx context.Context, key string) error {
	_, err := s.call(ctx, http.MethodDelete, key, nil, 200, 204, 404)
	return err
}

// sign adds an AWS Signature Version 4 that covers every header set so far.
// Paths need no further encoding, because bucket and key are restricted.
func (s *s3) sign(req *http.Request, body []byte, now time.Time) {
	stamp := now.UTC().Format("20060102T150405Z")
	digest := sha256.Sum256(body)
	payload := hex.EncodeToString(digest[:])
	req.Header.Set("X-Amz-Date", stamp)
	req.Header.Set("X-Amz-Content-Sha256", payload)
	values := map[string]string{"host": req.URL.Host}
	for name := range req.Header {
		values[strings.ToLower(name)] = strings.TrimSpace(req.Header.Get(name))
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	slices.Sort(names)
	headers := ""
	for _, name := range names {
		headers += name + ":" + values[name] + "\n"
	}
	signed := strings.Join(names, ";")
	canonical := sha256.Sum256([]byte(strings.Join([]string{req.Method, req.URL.EscapedPath(), "", headers, signed, payload}, "\n")))
	scope := strings.Join([]string{stamp[:8], s.region, "s3", "aws4_request"}, "/")
	key := []byte("AWS4" + s.secretKey)
	for _, part := range strings.Split(scope, "/") {
		key = keyed(key, part)
	}
	signature := keyed(key, strings.Join([]string{"AWS4-HMAC-SHA256", stamp, scope, hex.EncodeToString(canonical[:])}, "\n"))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.accessKey+"/"+scope+
		",SignedHeaders="+signed+",Signature="+hex.EncodeToString(signature))
}

func keyed(key []byte, text string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(text))
	return mac.Sum(nil)
}
