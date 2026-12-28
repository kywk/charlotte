package main

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"charlotte/internal/cases"
	"charlotte/internal/identity"
	"charlotte/internal/jobs"
	"charlotte/internal/mcp"
	"charlotte/internal/platform"
	"charlotte/internal/telemetry"
	"charlotte/web"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Set by deploy/release.sh.
var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Printf("charlotte %s %s/%s %s\n", version, runtime.GOOS, runtime.GOARCH, runtime.Version())
		return
	}
	if err := run(); err != nil {
		slog.Error("charlotte stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := platform.ParseConfig(os.Args[1:], os.Getenv("CHARLOTTE_DATABASE_URL"), os.Getenv("CHARLOTTE_ADDR"))
	if err != nil {
		return err
	}
	if err := cfg.ReadPassword(os.Getenv("CHARLOTTE_DATABASE_PASSWORD_FILE")); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	flush, err := telemetry.Start(ctx, version, cfg.Mode)
	if err != nil {
		return err
	}
	defer func() {
		// Shutdown already took up to 40 of the 60 seconds that systemd allows.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		flush(ctx)
	}()
	db, err := pgxpool.NewWithConfig(ctx, cfg.Database)
	if err != nil {
		return errors.New("cannot initialize database pool")
	}
	defer db.Close()

	health := &platform.Health{DB: db}
	mux := http.NewServeMux()
	health.Register(mux)
	var handler http.Handler = mux
	if cfg.Mode != "worker" {
		api := http.NewServeMux()
		if err := identity.Register(api, db); err != nil {
			return err
		}
		cases.Register(api, db)
		mcp.Register(api, db)
		mux.Handle("/api/", health.Guard(gzipAPI(api)))
		mux.Handle("/mcp", health.Guard(api))
		if handler, err = web.Handler(mux); err != nil {
			return err
		}
	}
	server := &http.Server{Handler: telemetry.HTTP(handler), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 128 << 10}
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	slog.Info("charlotte listening", "version", version, "mode", cfg.Mode, "addr", listener.Addr().String())
	served := make(chan error, 1)
	go func() {
		served <- server.Serve(listener)
		stop()
	}()
	var workers sync.WaitGroup
	if cfg.Mode != "api" {
		// One slow analysis must not hold up log searches.
		for range 4 {
			workers.Go(func() { work(ctx, health) })
		}
		workers.Go(func() { schedule(ctx, health) })
	}
	<-ctx.Done()
	stop()
	slog.Info("charlotte draining", "mode", cfg.Mode)
	drain, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = server.Shutdown(drain)
	if err != nil {
		server.Close()
	}
	workers.Wait()
	if serveErr := <-served; !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	return err
}

// New tenants can appear at any time, so recurring work is topped up each minute.
func schedule(ctx context.Context, h *platform.Health) {
	for {
		wait := time.Second
		if h.CachedReady(ctx) {
			wait = time.Minute
			if err := jobs.Schedule(ctx, h.DB); err != nil && ctx.Err() == nil {
				h.JobErrors.Add(1)
				slog.Warn("recurring jobs not scheduled")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func work(ctx context.Context, h *platform.Health) {
	const lease = 30 * time.Second
	id := rand.Text()
	for ctx.Err() == nil {
		if h.CachedReady(ctx) && ctx.Err() == nil {
			processed, err := jobs.RunOnce(ctx, h.DB, id, lease)
			if err != nil {
				h.JobErrors.Add(1)
				slog.Warn("worker iteration failed")
			} else if processed {
				h.JobsProcessed.Add(1)
				continue
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

var gzipPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		return w
	},
}

// gzipAPI compresses JSON API responses when the client accepts gzip, leaving
// binary downloads and already-encoded responses untouched.
func gzipAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipResponseWriter{ResponseWriter: w}
		defer gw.close()
		next.ServeHTTP(gw, r)
	})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz      *gzip.Writer
	decided bool
}

func (g *gzipResponseWriter) decide(status int) {
	if g.decided {
		return
	}
	g.decided = true
	if status == http.StatusNoContent || status == http.StatusNotModified || g.Header().Get("Content-Encoding") != "" {
		return
	}
	ct := g.Header().Get("Content-Type")
	if strings.HasPrefix(ct, "application/json") || strings.HasPrefix(ct, "application/problem+json") {
		g.Header().Del("Content-Length")
		g.Header().Set("Content-Encoding", "gzip")
		g.Header().Add("Vary", "Accept-Encoding")
		w := gzipPool.Get().(*gzip.Writer)
		w.Reset(g.ResponseWriter)
		g.gz = w
	}
}

func (g *gzipResponseWriter) WriteHeader(status int) {
	g.decide(status)
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if !g.decided {
		g.decide(http.StatusOK)
	}
	if g.gz != nil {
		return g.gz.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func (g *gzipResponseWriter) close() {
	if g.gz != nil {
		_ = g.gz.Close()
		gzipPool.Put(g.gz)
		g.gz = nil
	}
}
