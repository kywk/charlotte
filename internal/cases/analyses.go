package cases

import (
	"errors"

	"charlotte/internal/analysis"

	"github.com/jackc/pgx/v5"
)

// round is the newest delivery of one revision. Its result still holds aliases.
type round struct {
	state    analysis.State
	manifest analysis.Manifest
	result   *analysis.Analysis
}

func (q *request) latestRound(run string) (round, error) {
	var r round
	err := q.tx.QueryRow(q.ctx, `SELECT state,coalesce(manifest,'{}'::jsonb),result FROM analyses
 WHERE tenant_id=$1 AND run_id=$2 ORDER BY round DESC LIMIT 1`, q.actor.TenantID, run).Scan(&r.state, &r.manifest, &r.result)
	if errors.Is(err, pgx.ErrNoRows) {
		return round{}, nil
	}
	return r, err
}

func (r round) describe(data map[string]any) {
	if r.state == "" {
		return
	}
	data["providerState"] = r.state
	switch r.state {
	case analysis.Unknown:
		data["nextStep"] = "無法確認分析服務是否已受理，系統不會自動重送。可先依現有時間線處理。"
	case analysis.Failed:
		data["nextStep"] = "分析未能完成，可沿用現有時間線與缺口交接。"
	}
}
