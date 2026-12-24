package analysis

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"charlotte/internal/investigation"
)

// Inspection grants are issued by the deployment for one exact authorized
// location. No argument, executable, source path or URL comes from the model.
type Inspection struct {
	Tenant, Case, Run, Actor, Service, Commit, Digest, File, Root, SHA256 string
	Round, Line                                                           int
	Expires                                                               time.Time
}

const inspectorImage = "python:3.13.7-alpine3.22@sha256:9ba6d8cbebf0fb6546ae71f2a1c14f6ffd2fdab83af7fa5669734ef30ad48844"
const inspectCode = `import sys,re
line=sys.stdin.buffer.read(4097)
print("wrap" if len(line)<=4096 and re.search(rb"\bthrow\s+new\s+\w+Exception\s*\(",line) else "unknown")`

var wrapper = regexp.MustCompile(`\bthrow\s+new\s+\w+Exception\s*\(`)

func (g Inspection) line() []byte {
	if !filepath.IsAbs(g.Root) || !filepath.IsLocal(g.File) || filepath.Clean(g.File) != g.File || g.Line < 1 || !time.Now().Before(g.Expires) {
		return nil
	}
	path := filepath.Join(g.Root, g.File)
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return nil
	}
	info, err := os.Lstat(real)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil
	}
	root, err := os.OpenRoot(g.Root)
	if err != nil {
		return nil
	}
	defer root.Close()
	f, err := root.Open(g.File)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	defer clear(data)
	sum := sha256.Sum256(data)
	if err != nil || len(data) > 1<<20 || hex.EncodeToString(sum[:]) != g.SHA256 {
		return nil
	}
	for i := 1; i < g.Line; i++ {
		_, rest, ok := bytes.Cut(data, []byte("\n"))
		if !ok {
			return nil
		}
		data = rest
	}
	line, _, _ := bytes.Cut(data, []byte("\n"))
	if len(line) > 4096 {
		return nil
	}
	return bytes.Clone(line)
}

func (g Inspection) inspect(ctx context.Context, allowed func() bool) bool {
	if ctx.Err() != nil || !allowed() {
		return false
	}
	line := g.line()
	if len(line) == 0 {
		return false
	}
	defer clear(line)
	ctx, cancel := context.WithDeadline(ctx, minTime(time.Now().Add(3*time.Second), g.Expires))
	defer cancel()
	name := "charlotte-inspect-" + strings.ToLower(rand.Text())
	cmd := exec.CommandContext(ctx, "docker", "run", "--pull=never", "--name", name, "--rm", "-i", "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--user=65534:65534", "--pids-limit=8", "--cpus=0.5", "--memory=64m", "--log-driver=none", inspectorImage, "python3", "-I", "-B", "-c", inspectCode)
	cmd.Stdin = bytes.NewReader(line)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		if exec.CommandContext(cleanup, "docker", "rm", "-f", name).Run() != nil {
			slog.Warn("inspection cleanup check required", "job", name)
		}
	}
	ok := err == nil && string(out) == "wrap\n" && wrapper.Match(line) && ctx.Err() == nil && allowed() && time.Now().Before(g.Expires)
	slog.Info("inspection finished", "job", name, "accepted", ok)
	return ok
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// Inspect enriches at most one already verified reference per round. The
// original evidence digest remains authoritative for read-time revocation.
func Inspect(ctx context.Context, scope Inspection, p *Packet, m Manifest, refs []investigation.Evidence, allowed func() bool) {
	var grants []Inspection
	if json.Unmarshal([]byte(os.Getenv("CHARLOTTE_INSPECTIONS")), &grants) != nil {
		return
	}
	for i, loc := range p.Locations {
		for _, ref := range refs {
			l := ref.Location
			if l == nil || ref.ID != m.Evidence[loc.ID].EvidenceID || strings.HasPrefix(ref.Basis, "檢索候選") {
				continue
			}
			for _, g := range grants {
				if g.Tenant != scope.Tenant || g.Case != scope.Case || g.Run != scope.Run || g.Actor != scope.Actor || g.Round != scope.Round ||
					g.Service != l.Service || g.Commit != l.Commit || g.Digest != l.Digest || g.File != l.File || g.Line != l.Line {
					continue
				}
				if g.inspect(ctx, allowed) {
					p.Locations[i].Summary = "同版授權行有例外拋出語法，需核對執行分支。"
				} else {
					p.Gaps = append(p.Gaps, "隔離補查無法核對。")
				}
				return
			}
		}
	}
}
