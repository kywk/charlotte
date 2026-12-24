package jobs

import (
	"context"
	"errors"

	"charlotte/internal/investigation"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type investigationJob struct {
	id       string
	caseID   string
	scope    investigation.Scope
	plan     investigation.SearchPlan
	previous investigation.Report
}

func (j job) investigate(ctx context.Context, db *pgxpool.Pool) error {
	var run investigationJob
	run.plan.Tenant = j.tenant
	err := db.QueryRow(ctx, `SELECT i.id,i.case_id,i.clues,c.received_at,i.scope,i.retry_ids,coalesce(i.selected_id,''),coalesce(i.report,'{}'::jsonb)
 FROM investigations i JOIN case_files c ON (c.tenant_id,c.id)=(i.tenant_id,i.case_id)
 WHERE i.tenant_id=$1 AND i.job_id=$2 AND i.progress='searching'`, j.tenant, j.id).
		Scan(&run.id, &run.caseID, &run.plan.Clues, &run.plan.Received, &run.scope, &run.plan.Retry, &run.plan.SelectedID, &run.previous)
	if errors.Is(err, pgx.ErrNoRows) {
		return j.transact(ctx, db, func(tx pgx.Tx) error { return j.finish(ctx, tx, "completed") })
	}
	if err != nil {
		return err
	}
	run.plan.Limits = run.scope.Limits
	run.plan.Sources, err = investigation.Sources(ctx, db, j.tenant, run.scope.TeamID, run.scope.SystemID)
	if err != nil {
		return err
	}
	// Never hold a row lock or a pool connection during network I/O.
	run.plan.Allowed = func(ctx context.Context) bool {
		ok, err := j.current(ctx, db, run.scope)
		return err == nil && ok
	}
	report := investigation.Report{Calls: run.previous.Calls, ElapsedMs: run.previous.ElapsedMs}
	var attempts []investigation.Attempt
	progress := "failed"
	if run.plan.Allowed(ctx) {
		report, attempts, progress = run.plan.Run(ctx, run.previous)
	}
	return j.transact(ctx, db, func(tx pgx.Tx) error {
		// Case handlers lock the case before its investigations.
		_, err := tx.Exec(ctx, `SELECT FROM case_files WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, j.tenant, run.caseID)
		if err != nil {
			return err
		}
		current, err := j.current(ctx, tx, run.scope)
		if err != nil {
			return err
		}
		if !current {
			report, progress = investigation.Report{Calls: report.Calls, ElapsedMs: report.ElapsedMs}, "failed"
		}
		for n, a := range attempts {
			_, err := tx.Exec(ctx, `INSERT INTO investigation_queries
    (tenant_id,run_id,job_id,generation,ordinal,phase,source_id,source_version,query_hash,outcome)
    VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
				j.tenant, run.id, j.id, j.generation, n, a.Phase, a.Status.SourceID, a.SourceVersion, a.Hash[:], a.Status)
			if err != nil {
				return err
			}
		}
		if progress == "completed" && report.SelectedID != "" {
			if len(report.Faults) > 0 {
				for _, candidate := range report.Faults[len(report.Faults)-1].Candidates {
					j.committed(func() { telemetry.FaultConfidence(candidate.Confidence) })
				}
			}
			if progress, err = j.startAnalysis(ctx, tx, run.id); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE investigations SET report=$3,progress=$4,retry_ids=NULL
   WHERE tenant_id=$1 AND job_id=$2 AND progress='searching'`, j.tenant, j.id, report, progress)
		if err != nil {
			return err
		}
		return j.finish(ctx, tx, "completed")
	})
}

type investigationDB interface {
	investigation.Reader
	QueryRow(context.Context, string, ...any) pgx.Row
}

// authorizedRun leaves its EXISTS open so that each job adds its own conditions.
const authorizedRun = `SELECT EXISTS(
 SELECT FROM investigations i
 JOIN case_files c ON (c.tenant_id,c.id)=(i.tenant_id,i.case_id)
 JOIN memberships m ON (m.tenant_id,m.principal_id,m.version)=(i.tenant_id,i.actor_id,i.actor_version)
 JOIN member_teams t ON (t.tenant_id,t.member_id,t.team_id)=(m.tenant_id,m.id,c.team_id)
 WHERE i.tenant_id=$1 AND m.active AND c.team_id=$5 AND coalesce(c.system_id,'')=$6
 AND EXISTS(SELECT FROM jobs` + owned + `)
 AND EXISTS(SELECT FROM member_roles r WHERE (r.tenant_id,r.member_id)=(m.tenant_id,m.id)
     AND r.role_id IN ('support','support_lead','engineer','engineering_lead'))
 AND NOT EXISTS(SELECT FROM investigations newer WHERE newer.tenant_id=i.tenant_id
   AND newer.case_id=i.case_id AND newer.revision>i.revision)`

func (j job) current(ctx context.Context, db investigationDB, scope investigation.Scope) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, authorizedRun+` AND i.job_id=$2 AND i.progress='searching')`,
		j.tenant, j.id, j.worker, j.generation, scope.TeamID, scope.SystemID).Scan(&ok)
	if err != nil || !ok {
		return false, err
	}
	return j.sameScope(ctx, db, scope)
}

func (j job) sameScope(ctx context.Context, db investigationDB, scope investigation.Scope) (bool, error) {
	sources, err := investigation.Sources(ctx, db, j.tenant, scope.TeamID, scope.SystemID)
	return err == nil && scope.Same(investigation.NewScope(scope.TeamID, scope.SystemID, sources, scope.Limits)), err
}
