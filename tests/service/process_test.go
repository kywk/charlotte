//go:build integration

package service

import (
	"context"
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("CHARLOTTE_DATABASE_URL")
	if dsn == "" {
		t.Fatal("run with an isolated database via deploy/check.sh")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	must(t, err)
	t.Cleanup(db.Close)
	return db
}

func eventually(t *testing.T, check func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if check() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("condition not met in 10s")
}

func address(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer listener.Close()
	return listener.Addr().String()
}

func start(t *testing.T, mode string, ready int, env ...string) (string, *exec.Cmd) {
	t.Helper()
	addr := address(t)
	base := "http://" + addr
	cmd := exec.Command(os.Getenv("CHARLOTTE_BIN"), mode)
	cmd.Env = append(append(os.Environ(), "CHARLOTTE_ADDR="+addr), env...)
	cmd.Stderr = os.Stderr
	must(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			must(t, cmd.Process.Signal(syscall.SIGTERM))
			must(t, cmd.Wait())
		}
	})
	client := http.Client{Timeout: 3 * time.Second}
	eventually(t, func() bool {
		resp, err := client.Get(base + "/readyz")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == ready
	})
	return base, cmd
}

// Simulate a deployment with an incompatible version without altering Flyway history.
func TestIncompatibleSchema(t *testing.T) {
	db := database(t)
	schema := "incompatible_" + strings.ToLower(rand.Text())
	_, err := db.Exec(t.Context(), "CREATE SCHEMA "+schema+"; CREATE VIEW "+schema+
		".flyway_schema_history AS SELECT installed_rank, success, '99' AS version FROM public.flyway_schema_history")
	must(t, err)
	defer db.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	dsn, err := url.Parse(os.Getenv("CHARLOTTE_DATABASE_URL"))
	must(t, err)
	query := dsn.Query()
	query.Set("search_path", schema+",public")
	dsn.RawQuery = query.Encode()
	base, _ := start(t, "all", 503, "CHARLOTTE_DATABASE_URL="+dsn.String())
	resp, err := http.Get(base + "/livez")
	must(t, err)
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal("liveness must be independent of readiness")
	}
}

func TestWorkerRecovery(t *testing.T) {
	db := database(t)
	ctx := t.Context()
	tenant := "recovery-" + rand.Text()
	_, err := db.Exec(ctx, "INSERT INTO tenants(id) VALUES ($1)", tenant)
	must(t, err)
	defer db.Exec(ctx, "DELETE FROM tenants WHERE id=$1", tenant)
	defer db.Exec(ctx, "DELETE FROM jobs WHERE tenant_id=$1", tenant)
	start(t, "api", 200)
	// Block the effect, not the claim. The process dies with a committed lease.
	tx, err := db.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "LOCK TABLE sessions IN SHARE MODE")
	must(t, err)
	_, err = db.Exec(ctx, "INSERT INTO jobs(tenant_id,kind) VALUES ($1,'cleanup_expired_sessions')", tenant)
	must(t, err)
	state := func(status string, generation int) bool {
		var matches bool
		must(t, db.QueryRow(ctx, "SELECT status=$2 AND generation=$3 FROM jobs WHERE tenant_id=$1 AND kind='cleanup_expired_sessions'", tenant, status, generation).Scan(&matches))
		return matches
	}
	_, worker := start(t, "worker", 200)
	eventually(t, func() bool { return state("running", 1) })
	must(t, worker.Process.Kill())
	_ = worker.Wait()
	_, err = db.Exec(ctx, "UPDATE jobs SET lease_until=now()-interval '1 second' WHERE tenant_id=$1 AND status='running'", tenant)
	must(t, err)
	must(t, tx.Rollback(ctx))
	base, _ := start(t, "all", 200)
	eventually(t, func() bool { return state("completed", 2) })
	// Other tenants' recurring jobs also count, so the exact number is not fixed.
	eventually(t, func() bool {
		resp, err := http.Get(base + "/metrics")
		must(t, err)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		must(t, err)
		return !strings.Contains(string(body), "charlotte_jobs_processed_total 0\n")
	})
}
