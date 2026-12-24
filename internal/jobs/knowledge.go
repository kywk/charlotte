package jobs

import (
	"context"
	"errors"
	"time"

	"charlotte/internal/knowledge"
	"charlotte/internal/sites"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const embedTimeout = 30 * time.Second

// embedArticle gives an approved article the vector of the tenant's current
// model. Without an approved model it ends, and saving one queues it again.
func (j job) embedArticle(ctx context.Context, db *pgxpool.Pool) error {
	var id, text, saved, selected string
	var version int64
	// The most telling fields come first, because models limit their input.
	err := db.QueryRow(ctx, `SELECT a.id,a.version,left(concat_ws(E'\n',a.title,a.symptoms,a.confirmed_cause,a.solution),4000),
  coalesce(a.embedding_ref,''),coalesce(p.settings->>'knowledgeRef','')
 FROM articles a LEFT JOIN case_policies p ON p.tenant_id=a.tenant_id
 WHERE a.tenant_id=$1 AND a.job_id=$2 AND a.status='approved'
  AND a.reviewed_at>=coalesce(now()-make_interval(days=>(p.settings->'retentionDays'->>'knowledge')::int),a.reviewed_at)`,
		j.tenant, j.id).Scan(&id, &version, &text, &saved, &selected)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	done := func(tx pgx.Tx) error { return j.finish(ctx, tx, "completed") }
	site, denied := sites.Find(sites.Embedding, j.tenant, selected)
	if err != nil || denied != nil || saved == knowledge.Ref(site) {
		return j.transact(ctx, db, done)
	}
	traced, span := telemetry.ModelRequest(ctx, "embedding")
	sending, cancel := context.WithTimeout(traced, embedTimeout)
	vector, err := knowledge.Embed(sending, site, text)
	cancel()
	span.End(result(err))
	if err != nil {
		// A lasting failure must not keep calling the endpoint at full rate.
		delay := min(30*time.Second<<min(j.generation-1, 7), time.Hour)
		return j.transact(ctx, db, func(tx pgx.Tx) error { return j.again(ctx, tx, delay) })
	}
	return j.transact(ctx, db, func(tx pgx.Tx) error {
		// Saving settings waits for this lock, so a changed model is never missed.
		var current string
		err := tx.QueryRow(ctx, `SELECT coalesce(settings->>'knowledgeRef','') FROM case_policies WHERE tenant_id=$1 FOR SHARE`, j.tenant).Scan(&current)
		if err != nil {
			return err
		}
		if now, err := sites.Find(sites.Embedding, j.tenant, current); err != nil || now != site {
			return j.again(ctx, tx, 0)
		}
		_, err = tx.Exec(ctx, `UPDATE articles SET embedding=$4::text::public.vector,embedding_ref=$5
 WHERE tenant_id=$1 AND id=$2 AND version=$3 AND status='approved'`, j.tenant, id, version, vector, knowledge.Ref(site))
		if err != nil {
			return err
		}
		return done(tx)
	})
}
