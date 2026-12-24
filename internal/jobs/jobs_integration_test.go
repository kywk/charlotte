//go:build integration

package jobs

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Use a separate schema so a test worker can never claim a pre-existing job.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	migration, err := os.ReadFile("../../db/migration/V2__jobs.sql")
	if err != nil {
		t.Fatal(err)
	}
	return schemaPool(t, `
        CREATE TABLE tenants(id text PRIMARY KEY);
        CREATE TABLE sessions(tenant_id text, expires_at timestamptz);
        INSERT INTO tenants VALUES ('a'),('b');
    `+string(migration)+`
    ALTER TABLE jobs ADD COLUMN traceparent text;`)
}

func schemaPool(t *testing.T, setup string) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("CHARLOTTE_DATABASE_URL")
	if url == "" {
		t.Fatal("set CHARLOTTE_DATABASE_URL to run PostgreSQL tests")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "jobs_" + strings.ToLower(rand.Text())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 4
	ctx := t.Context()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err = db.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	execSQL(t, db, setup)
	return db
}

func execSQL(t *testing.T, db *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := db.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

func requireTrue(t *testing.T, db *pgxpool.Pool, sql string) {
	t.Helper()
	var ok bool
	if err := db.QueryRow(t.Context(), sql).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("condition failed: %s", sql)
	}
}

func TestCompetingWorkers(t *testing.T) {
	db := testPool(t)
	ctx := t.Context()
	execSQL(t, db, `
        INSERT INTO jobs(tenant_id,kind) VALUES ('a','cleanup_expired_sessions');
        INSERT INTO sessions VALUES ('a',now()),('a',now()+interval '1 day'),('b',now());`)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, worker := range []string{"first", "second"} {
		go func() {
			<-start
			claimed, err := RunOnce(ctx, db, worker, time.Minute)
			if !claimed && err == nil {
				err = pgx.ErrNoRows
			}
			results <- err
		}()
	}
	close(start)
	wins := 0
	for range 2 {
		switch err := <-results; err {
		case nil:
			wins++
		case pgx.ErrNoRows:
		default:
			t.Error(err)
		}
	}
	if wins != 1 {
		t.Fatalf("got %d claims, want 1", wins)
	}
	requireTrue(t, db, `SELECT status='completed' AND generation=1 FROM jobs`)
	requireTrue(t, db, `SELECT count(*)=2 AND count(*) FILTER (WHERE tenant_id='a' AND expires_at>now())=1
        AND count(*) FILTER (WHERE tenant_id='b')=1 FROM sessions`)
}

func TestExpiredLease(t *testing.T) {
	db := testPool(t)
	ctx := t.Context()
	execSQL(t, db, `INSERT INTO jobs(tenant_id,kind) VALUES ('a','cleanup_expired_sessions');
        INSERT INTO sessions VALUES ('a',now())`)
	old, err := claim(ctx, db, "same", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, db, `UPDATE jobs SET lease_until=now()-interval '1 second'`)
	if err := old.execute(ctx, db); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("expired completion: %v", err)
	}
	current, err := claim(ctx, db, "same", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if current.generation != old.generation+1 {
		t.Fatal("generation did not advance")
	}
	if err := old.execute(ctx, db); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale completion: %v", err)
	}
	if err := old.retry(ctx, db); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale retry: %v", err)
	}
	requireTrue(t, db, "SELECT count(*)=1 FROM sessions")
	if err := current.execute(ctx, db); err != nil {
		t.Fatal(err)
	}
	requireTrue(t, db, "SELECT count(*)=0 FROM sessions")
}

func TestSkipLockedAndRetry(t *testing.T) {
	db := testPool(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	execSQL(t, db, `INSERT INTO jobs(tenant_id,kind) VALUES ('a','cleanup_expired_sessions'),('b','unknown')`)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, "SELECT id FROM jobs WHERE tenant_id='a' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	if got, err := RunOnce(ctx, db, "worker", time.Minute); !got || !errors.Is(err, errUnsupported) {
		t.Fatalf("unknown: %v %v", got, err)
	}
	requireTrue(t, db, `SELECT status='pending' AND run_at>now() AND worker_id IS NULL AND lease_until IS NULL
        FROM jobs WHERE tenant_id='b'`)
	if got, err := RunOnce(ctx, db, "worker", time.Minute); got || err != nil {
		t.Fatalf("early retry: %v %v", got, err)
	}
}
