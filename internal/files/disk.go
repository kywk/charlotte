package files

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

type disk string

// The directory must already exist under its real path. Creating it here would
// hide an unmounted volume.
func newDisk(path string) (Store, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, ErrNotConfigured
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return nil, ErrNotConfigured
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return nil, ErrNotConfigured
	}
	return disk(path), nil
}

// use runs fn inside the directory. os.Root also refuses links leading out.
func (d disk) use(ctx context.Context, key string, fn func(*os.Root) error) error {
	if !keyPattern.MatchString(key) {
		return errStore
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := os.OpenRoot(string(d))
	if err != nil {
		return errStore
	}
	defer root.Close()
	if fn(root) != nil {
		return errStore
	}
	return nil
}

func (d disk) Put(ctx context.Context, key string, body []byte) error {
	return d.use(ctx, key, func(root *os.Root) error {
		temp := "." + rand.Text()
		f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(body)
		if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
			err = root.Rename(temp, key)
		}
		if err != nil {
			_ = root.Remove(temp)
			return err
		}
		dir, err := root.Open(".")
		if err != nil {
			return err
		}
		return errors.Join(dir.Sync(), dir.Close())
	})
}

func (d disk) Get(ctx context.Context, key string) (body []byte, err error) {
	err = d.use(ctx, key, func(root *os.Root) error {
		f, err := root.Open(key)
		if err != nil {
			return err
		}
		defer f.Close()
		body, err = readBounded(f)
		return err
	})
	return body, err
}

func (d disk) Delete(ctx context.Context, key string) error {
	return d.use(ctx, key, func(root *os.Root) error {
		if err := root.Remove(key); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	})
}

func readBounded(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil || len(body) > MaxBytes {
		return nil, errStore
	}
	return body, nil
}
