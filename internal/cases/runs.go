package cases

import (
	"errors"
	"slices"
	"strings"

	"charlotte/internal/investigation"
	"charlotte/internal/telemetry"
	"github.com/jackc/pgx/v5"
)

func (q *request) runScope(f file) (investigation.Scope, error) {
	policy, err := q.policy()
	if err != nil {
		return investigation.Scope{}, err
	}
	sources, err := investigation.Sources(q.ctx, q.tx, q.actor.TenantID, f.TeamID, f.SystemID)
	return investigation.NewScope(f.TeamID, f.SystemID, sources, policy.Settings.Limits), err
}

func (q *request) enqueue() (int64, error) {
	var id int64
	err := q.tx.QueryRow(q.ctx, `INSERT INTO jobs(tenant_id,kind,traceparent) VALUES($1,'log_investigation',$2) RETURNING id`,
		q.actor.TenantID, telemetry.Traceparent(q.ctx)).Scan(&id)
	return id, err
}

func (q *request) newRun(f *file) error {
	if f.RunID == "" {
		return q.startRun(f, "", nil)
	}
	if f.Progress == "searching" {
		return fail(409, "search_in_progress")
	}
	// New clues discard old observations, but not the case's query spending.
	var spent investigation.Report
	err := q.tx.QueryRow(q.ctx, `SELECT coalesce((report->>'Calls')::int,0),
 coalesce((report->>'ElapsedMs')::bigint,0) FROM investigations
 WHERE tenant_id=$1 AND case_id=$2 AND id=$3`, q.actor.TenantID, f.ID, f.RunID).Scan(&spent.Calls, &spent.ElapsedMs)
	if err != nil {
		return err
	}
	return q.startRun(f, "", &spent)
}

func (q *request) startRun(f *file, selected string, prior *investigation.Report) error {
	c := f.Intake.Clues
	scope, err := q.runScope(*f)
	if err != nil {
		return err
	}
	var job *int64
	f.Progress = "waiting_clues"
	if c.TraceID != "" || c.OccurredAt != "" && (c.TracePrefix != "" || c.ErrorCode != "") {
		if prior != nil && prior.Exhausted(scope.Limits) {
			return fail(429, "query_limit")
		}
		f.Progress = "searching"
		id, err := q.enqueue()
		if err != nil {
			return err
		}
		job = &id
	}
	f.Revision++
	return q.tx.QueryRow(q.ctx, `INSERT INTO investigations(tenant_id,case_id,revision,progress,clues,job_id,actor_id,actor_version,scope,report,selected_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,nullif($11,'')) RETURNING id`, q.actor.TenantID, f.ID, f.Revision, f.Progress, c, job, q.actor.UserID, q.actor.Version, scope, prior, selected).Scan(&f.RunID)
}

func (q *request) currentReport(f file) (investigation.Report, error) {
	var scope investigation.Scope
	var report investigation.Report
	if f.Progress == "searching" {
		return report, fail(409, "search_in_progress")
	}
	// A round may be about to extend this report. New clues still start another revision.
	if f.Progress == "verifying" || f.Progress == "analyzing" {
		return report, fail(409, "analysis_in_progress")
	}
	err := q.tx.QueryRow(q.ctx, `SELECT coalesce(scope,'{}'::jsonb),coalesce(report,'{}'::jsonb)
 FROM investigations WHERE tenant_id=$1 AND case_id=$2 AND id=$3 FOR UPDATE`, q.actor.TenantID, f.ID, f.RunID).Scan(&scope, &report)
	if err != nil {
		return report, err
	}
	current, err := q.runScope(f)
	if err != nil {
		return report, err
	}
	if !scope.Same(current) {
		return report, fail(409, "source_scope_changed")
	}
	if report.Exhausted(current.Limits) {
		return report, fail(429, "query_limit")
	}
	return report, nil
}

func (q *request) confirm(f *file, previous, candidate, reason string) (result, error) {
	if previous != f.RunID || candidate == "" || f.Progress != "awaiting_candidate" {
		return result{}, fail(422, "invalid_candidate")
	}
	report, err := q.currentReport(*f)
	if err != nil {
		return result{}, err
	}
	if !report.HasCandidate(candidate) {
		return result{}, fail(422, "unknown_candidate")
	}
	// Reuse the exact entry observations the operator saw, never an unrelated revision.
	// A repair check keeps the original intake intact. When resolving
	// ambiguity, carry the selected revision's clues, not the intake trace.
	original := f.Intake.Clues
	if err = q.tx.QueryRow(q.ctx, `SELECT clues FROM investigations WHERE tenant_id=$1 AND case_id=$2 AND id=$3 AND purged_at IS NULL`, q.actor.TenantID, f.ID, previous).Scan(&f.Intake.Clues); err != nil {
		return result{}, err
	}
	report.Downstream = nil
	if err = q.startRun(f, candidate, &report); err != nil {
		return result{}, err
	}
	f.Intake.Clues = original
	if err = q.save(f, f.Status, "select_candidate", reason, ""); err != nil {
		return result{}, err
	}
	return result{202, runRef{f.RunID, f.ID, f.Revision, f.Progress}, f.Version}, nil
}

func retryInvestigation(q *request) (result, error) {
	if !slices.Contains(q.actor.Permissions, "evidence:read") {
		return result{}, fail(403, "forbidden")
	}
	var input struct {
		Reason    string   `json:"reason"`
		SourceIDs []string `json:"sourceIds"`
	}
	if err := q.decode(&input); err != nil {
		return result{}, err
	}
	if strings.TrimSpace(input.Reason) == "" || input.SourceIDs != nil && len(input.SourceIDs) == 0 {
		return result{}, fail(400, "invalid_retry")
	}
	f, err := q.load(q.r.PathValue("id"), true)
	if err != nil {
		return result{}, err
	}
	if err = q.match(f.Version); err != nil {
		return result{}, err
	}
	if f.RunID != q.r.PathValue("runId") || f.Status == "closed" || f.Status == "resolved" {
		return result{}, fail(409, "stale_investigation")
	}
	report, err := q.currentReport(f)
	if err != nil {
		return result{}, err
	}
	missing := report.Missing()
	if len(missing) == 0 {
		return result{}, fail(409, "nothing_to_retry")
	}
	if input.SourceIDs == nil {
		input.SourceIDs = missing
	}
	for _, id := range input.SourceIDs {
		if !slices.Contains(missing, id) {
			return result{}, fail(422, "not_missing")
		}
	}
	id, err := q.enqueue()
	if err != nil {
		return result{}, err
	}
	_, err = q.tx.Exec(q.ctx, `UPDATE investigations SET job_id=$3,actor_id=$4,actor_version=$5,retry_ids=$6,progress='searching'
 WHERE tenant_id=$1 AND id=$2`, q.actor.TenantID, f.RunID, id, q.actor.UserID, q.actor.Version, input.SourceIDs)
	if err != nil {
		return result{}, err
	}
	if err = q.save(&f, f.Status, "retry_sources", input.Reason, ""); err != nil {
		return result{}, err
	}
	return result{202, runRef{f.RunID, f.ID, f.Revision, "searching"}, f.Version}, nil
}

func (q *request) projectRun(id, runID string) (result, error) {
	f, err := q.load(id, false)
	if err != nil {
		return result{}, err
	}
	var ref runRef
	var actor string
	var scope investigation.Scope
	var report investigation.Report
	var purged bool
	err = q.tx.QueryRow(q.ctx, `SELECT id,case_id,revision,progress,coalesce(scope,'{}'::jsonb),coalesce(report,'{}'::jsonb),coalesce(actor_id,''),purged_at IS NOT NULL
 FROM investigations WHERE tenant_id=$1 AND case_id=$2 AND id=$3`, q.actor.TenantID, id, runID).Scan(&ref.ID, &ref.CaseID, &ref.Revision, &ref.Progress, &scope, &report, &actor, &purged)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, fail(404, "not_found")
	}
	if err != nil {
		return result{}, err
	}
	data := map[string]any{"run": ref, "candidates": []any{}, "coverage": []any{}}
	describeRun(data, ref.Progress)
	latest, err := q.latestRound(runID)
	if err != nil {
		return result{}, err
	}
	p, err := q.policy()
	if err != nil {
		return result{}, err
	}
	if f.expired(p.Settings, "analysis", q.now) || latest.expired {
		latest = round{state: latest.state, expired: latest.state != ""}
	}
	latest.describe(data, ref.Progress)
	if purged || f.expired(p.Settings, "evidence", q.now) {
		// Conclusions cannot be checked without their evidence, so neither is shown.
		data["nextStep"] = "調查證據已過保存期限，僅保留案件處理歷程。"
		return result{status: 200, data: data}, nil
	}
	current, err := q.runScope(f)
	if err != nil {
		return result{}, err
	}
	if !scope.Same(current) {
		data["nextStep"] = "來源範圍已變更，請重新調查。"
		return result{status: 200, data: data}, nil
	}
	engineering := slices.Contains(q.actor.Permissions, "evidence:read")
	if ref.ID == f.RunID {
		repair, err := q.repairProjection(f, report, engineering, !f.expired(p.Settings, "analysis", q.now))
		if err != nil {
			return result{}, err
		}
		if repair != nil {
			data["repair"] = repair
		}
	}
	if len(report.Coverage) == 0 {
		if ref.Progress == "completed" {
			data["nextStep"] = "舊版調查沒有可核對的日誌，請重新調查。"
		}
		return result{status: 200, data: data}, nil
	}
	analyzed := latest.usable() && ref.Progress == "completed" && ref.ID == f.RunID && report.SelectedID != ""
	if engineering {
		if report.SelectedID != "" && slices.Contains([]string{"verifying", "analyzing", "completed"}, ref.Progress) {
			q.lookup = report.Lookup(current, q.actor.TenantID, id, runID, actor, q.actor.UserID)
		}
	} else {
		// Support reads what the investigator could verify, never the references.
		if analyzed && latest.cites("location") {
			q.lookup = report.Lookup(current, q.actor.TenantID, id, runID, actor, actor)
		}
		for i := range report.Coverage {
			report.Coverage[i].Sources = nil
		}
	}
	data["coverage"] = report.Coverage
	data["candidates"] = report.Candidates
	if report.SelectedID != "" {
		data["selectedId"] = report.SelectedID
	}
	if ref.Progress != "searching" {
		if len(report.Gaps) > 0 {
			if ref.Progress != "verifying" && ref.Progress != "analyzing" {
				data["nextStep"] = "部分日誌或關聯尚待查證，請確認候選與缺口。"
			}
			data["assessment"] = map[string]any{"preliminary": true, "summary": "目前資料不足以判定異常原因。", "nextSteps": []string{"補充線索或請工程人員查證缺漏來源。"}}
		} else if ref.Progress == "completed" && report.SelectedID != "" {
			data["assessment"] = map[string]any{"preliminary": true, "summary": "已確認符合線索的操作，仍需核對實際影響。",
				"nextSteps": []string{"向報案人確認操作結果與影響範圍。"}, "suggestedReply": "我們已受理您的回報，正在確認操作結果。"}
		} else if report.Coverage[0].Coverage == "unknown" {
			data["nextStep"] = "沒有可查詢的入口，請確認系統與來源設定。"
		}
	}
	latest.describe(data, ref.Progress)
	// Runs after the last transaction, with only what could be verified for this read.
	q.project = func(extra []investigation.Evidence, gaps []string) {
		evidence := slices.Concat(report.Evidence, extra)
		if engineering {
			if len(evidence) > 0 {
				data["evidence"] = evidence
			}
			if all := slices.Concat(report.Gaps, gaps); len(all) > 0 {
				data["gaps"] = all
			}
		}
		if analyzed {
			latest.apply(data, evidence, engineering)
		}
	}
	return result{status: 200, data: data}, nil
}
