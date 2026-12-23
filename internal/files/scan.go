package files

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"time"
)

// Scanner reports whether content is safe to hand out. An error means that the
// check did not happen, which must never count as clean.
type Scanner interface {
	Clean(ctx context.Context, body []byte) (bool, error)
}

// formatOnly relies on the content type check made at upload.
type formatOnly struct{}

func (formatOnly) Clean(context.Context, []byte) (bool, error) { return true, nil }

var errScan = errors.New("files: scanner unavailable")

type clamd string

// Clean uses the clamd INSTREAM command: length-prefixed chunks, then a zero length.
func (address clamd) Clean(ctx context.Context, body []byte) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", string(address))
	if err != nil {
		return false, errScan
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })()

	const chunk = 64 << 10
	message := []byte("zINSTREAM\x00")
	for len(body) > 0 {
		n := min(chunk, len(body))
		message = append(binary.BigEndian.AppendUint32(message, uint32(n)), body[:n]...)
		body = body[n:]
	}
	if _, err = conn.Write(binary.BigEndian.AppendUint32(message, 0)); err != nil {
		return false, errScan
	}
	reply, err := io.ReadAll(io.LimitReader(conn, 4096))
	if err != nil {
		return false, errScan
	}
	verdict := strings.TrimRight(string(reply), "\x00\n")
	switch {
	case verdict == "stream: OK":
		return true, nil
	case strings.HasPrefix(verdict, "stream: ") && strings.HasSuffix(verdict, " FOUND"):
		return false, nil
	}
	return false, errScan
}
