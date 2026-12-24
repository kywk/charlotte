// Package files keeps private attachments outside the database.
package files

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"time"
)

// MaxBytes limits one attachment.
const MaxBytes = 10 << 20

const callTimeout = 30 * time.Second

// Store holds blobs under opaque keys. Deleting a missing key succeeds, so an
// interrupted purge can run again.
type Store interface {
	Put(ctx context.Context, key string, body []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

// Tidier is implemented by stores that can hold leftovers without a key.
type Tidier interface {
	Tidy(ctx context.Context, before time.Time) error
}

var ErrNotConfigured = errors.New("files: attachment storage not configured")

// Errors never repeat paths, endpoints or keys.
var errStore = errors.New("files: attachment storage failed")

// A leading dot is reserved for temporary files.
var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type config struct {
	Store     string          `json:"store"`
	Path      string          `json:"path"`
	Endpoint  string          `json:"endpoint"`
	Bucket    string          `json:"bucket"`
	Region    string          `json:"region"`
	AccessKey string          `json:"accessKey"`
	SecretKey string          `json:"secretKey"`
	Scanner   json.RawMessage `json:"scanner"`
}

// Open returns the store described by CHARLOTTE_ATTACHMENTS.
func Open() (Store, error) {
	store, _, err := open()
	return store, err
}

// OpenScanner returns the scanner described by CHARLOTTE_ATTACHMENTS.
func OpenScanner() (Scanner, error) {
	_, scanner, err := open()
	return scanner, err
}

// One invalid part disables attachments as a whole, because a store without a
// scanner would accept files that nobody checks.
func open() (Store, Scanner, error) {
	var c config
	if decodeStrict(os.Getenv("CHARLOTTE_ATTACHMENTS"), &c) != nil {
		return nil, nil, ErrNotConfigured
	}
	scanner, err := c.scanner()
	if err != nil {
		return nil, nil, err
	}
	var store Store
	switch {
	case c.Store == "file" && c.Endpoint+c.Bucket+c.Region+c.AccessKey+c.SecretKey == "":
		store, err = newDisk(c.Path)
	case c.Store == "s3" && c.Path == "":
		store, err = newS3(c)
	default:
		err = ErrNotConfigured
	}
	if err != nil {
		return nil, nil, err
	}
	return store, scanner, nil
}

func (c config) scanner() (Scanner, error) {
	var name string
	if json.Unmarshal(c.Scanner, &name) == nil && name == "format-only" {
		return formatOnly{}, nil
	}
	var remote struct {
		Clamd string `json:"clamd"`
	}
	if decodeStrict(string(c.Scanner), &remote) != nil {
		return nil, ErrNotConfigured
	}
	if host, port, err := net.SplitHostPort(remote.Clamd); err != nil || host == "" || port == "" {
		return nil, ErrNotConfigured
	}
	return clamd(remote.Clamd), nil
}

func decodeStrict(raw string, v any) error {
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return ErrNotConfigured
	}
	return nil
}
