// Package files keeps private attachments outside the database.
package files

import (
	"context"
	"errors"
)

// Store holds blobs under opaque keys. Deleting a missing key succeeds, so an
// interrupted purge can run again.
type Store interface {
	Put(ctx context.Context, key string, body []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

var ErrNotConfigured = errors.New("files: attachment storage not configured")

// Open returns the store described by CHARLOTTE_ATTACHMENTS.
func Open() (Store, error) { return nil, ErrNotConfigured }
