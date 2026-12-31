package jobs

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"charlotte/internal/analysis"
	"charlotte/internal/investigation"
	"charlotte/internal/phrase"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const resumeTimeout = 15 * time.Second

var errDispatched = errors.New("jobs: analysis round already advanced")

// Tests replace this to count dispatches without a network peer.
var openClient = analysis.Open

type lookupOutcome struct {
	Kind       string `json:"kind"`
	EvidenceID string `json:"evidenceId"`
	Outcome    string `json:"outcome"` // executed, duplicate, denied or exhausted
}

type analysisRound struct {
	caseID, runID, actor string
	number               int
	provider             analysis.Provider
	message              string
	state                analysis.State
	packet               *analysis.Packet
	manifest             analysis.Manifest
	task, conversation   string
	symptoms             string
	received             time.Time
	clues                investigation.Clues
	scope                investigation.Scope
	report               investigation.Report
}

// startAnalysis adds a round for the current provider and returns the run's next progress.
func (j job) startAnalysis(ctx context.Context, tx pgx.Tx, run string) (string, error) {
	provider, err := analysis.Selected(ctx, tx, j.tenant)
	if err != nil || provider == nil {
		return "completed", err
	}
	progress, status, state, reason := "verifying", "pending", analysis.Pending, ""
	if _, err := analysis.Authorize(j.tenant, *provider); err != nil {
		progress, status, state, reason = "completed", "completed", analysis.Failed, "not_authorized"
	}
	_, err = tx.Exec(ctx, `WITH queued AS (
   INSERT INTO jobs(tenant_id,kind,status,traceparent) VALUES($1,'analysis',$3,$7) RETURNING id)
 INSERT INTO analyses(tenant_id,case_id,run_id,round,job_id,actor_id,actor_version,provider,state,reason,finished_at)
 SELECT i.tenant_id,i.case_id,i.id,
   1+coalesce((SELECT max(a.round) FROM analyses a WHERE a.tenant_id=$1 AND a.run_id=$2),0),
   queued.id,i.actor_id,i.actor_version,$4,$5,nullif($6,''),CASE WHEN $5='failed' THEN clock_timestamp() END
 FROM investigations i, queued WHERE i.tenant_id=$1 AND i.id=$2`,
		j.tenant, run, status, provider, string(state), reason, telemetry.Traceparent(ctx))
	return progress, err
}

func (j job) analyze(ctx context.Context, db *pgxpool.Pool) error {
	r := &analysisRound{}
	err := db.QueryRow(ctx, `SELECT a.case_id,a.run_id,a.actor_id,a.round,a.provider,a.message_id,a.state,a.packet,
   coalesce(a.manifest,'{}'::jsonb),coalesce(a.task_id,''),coalesce(a.context_id,''),
   CASE WHEN (SELECT action FROM case_events e WHERE e.tenant_id=c.tenant_id AND e.case_id=c.id
     AND e.action IN ('received','reopen','supplement','repair_check') AND (e.details->>'revision')::bigint<=i.revision
     ORDER BY e.version DESC LIMIT 1)='repair_check'
   THEN '修復後重測。僅核對本次操作的結果與缺口，單次成功不能推論全面恢復。'
   ELSE concat_ws(E'\n', coalesce(nullif(c.intake->>'description',''),c.summary),
     '來電者補充（待核對）：' || nullif(i.clues->>'callerAnswer','')) END,c.received_at,i.clues,i.scope,coalesce(i.report,'{}'::jsonb)
 FROM analyses a JOIN investigations i ON (i.tenant_id,i.id)=(a.tenant_id,a.run_id)
 JOIN case_files c ON (c.tenant_id,c.id)=(a.tenant_id,a.case_id)
 WHERE a.tenant_id=$1 AND a.job_id=$2 AND a.finished_at IS NULL`, j.tenant, j.id).
		Scan(&r.caseID, &r.runID, &r.actor, &r.number, &r.provider, &r.message, &r.state, &r.packet,
			&r.manifest, &r.task, &r.conversation, &r.symptoms, &r.received, &r.clues, &r.scope, &r.report)
	if errors.Is(err, pgx.ErrNoRows) {
		return j.transact(ctx, db, func(tx pgx.Tx) error { return j.finish(ctx, tx, "completed") })
	}
	if err != nil {
		return err
	}
	switch r.state {
	case analysis.Pending:
		if r.packet == nil {
			if ok, err := j.prepare(ctx, db, r); !ok || err != nil {
				return err
			}
		}
		return j.dispatch(ctx, db, r)
	case analysis.Completed:
		// The previous worker stopped after reserving a follow-up. Its queries stay spent.
		_, err := j.guarded(ctx, db, r, func(tx pgx.Tx) error { return j.advance(ctx, tx, r) })
		return err
	default:
		return j.resume(ctx, db, r)
	}
}

// guarded runs fn while holding the case, so no newer revision can appear. When
// the round is no longer valid it ends the round instead and returns false.
func (j job) guarded(ctx context.Context, db *pgxpool.Pool, r *analysisRound, fn func(pgx.Tx) error) (ok bool, err error) {
	err = j.transact(ctx, db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT FROM case_files WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, j.tenant, r.caseID)
		if err != nil {
			return err
		}
		if ok, err = j.analyzable(ctx, tx, r); err != nil {
			return err
		}
		if ok {
			return fn(tx)
		}
		state := analysis.Cancelled
		if r.state == analysis.Completed {
			state = analysis.Completed
		}
		return j.closeRound(ctx, tx, r, state, "stale", nil)
	})
	return ok && err == nil, err
}

func (j job) analyzable(ctx context.Context, db investigationDB, r *analysisRound) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, authorizedRun+` AND i.progress IN ('verifying','analyzing') AND i.report->>'SelectedID'=$7
 AND EXISTS(SELECT FROM analyses a WHERE a.tenant_id=$1 AND a.job_id=$2 AND a.finished_at IS NULL
   AND (a.run_id,a.actor_id,a.actor_version)=(i.id,i.actor_id,i.actor_version)
   AND NOT EXISTS(SELECT FROM analyses later WHERE (later.tenant_id,later.run_id)=(a.tenant_id,a.run_id) AND later.round>a.round)))`,
		j.tenant, j.id, j.worker, j.generation, r.scope.TeamID, r.scope.SystemID, r.report.SelectedID).Scan(&ok)
	if err != nil || !ok {
		return false, err
	}
	if ok, err = j.sameScope(ctx, db, r.scope); err != nil || !ok {
		return false, err
	}
	provider, err := analysis.Selected(ctx, db, j.tenant)
	if err != nil || provider == nil {
		return false, err
	}
	_, denied := analysis.Authorize(j.tenant, r.provider)
	return denied == nil, nil
}

// closeRound also completes the job. It only touches this run, and only while
// this is still its latest round.
func (j job) closeRound(ctx context.Context, tx pgx.Tx, r *analysisRound, state analysis.State, reason string, result *analysis.Checked) error {
	_, err := tx.Exec(ctx, `UPDATE investigations i SET progress='completed'
 WHERE i.tenant_id=$1 AND i.id=$2 AND i.progress IN ('verifying','analyzing')
 AND NOT EXISTS(SELECT FROM analyses a WHERE (a.tenant_id,a.run_id)=(i.tenant_id,i.id) AND a.round>$3)`,
		j.tenant, r.runID, r.number)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE analyses SET state=$3,reason=nullif($4,''),result=$5,
   task_id=nullif($6,''),context_id=nullif($7,''),finished_at=clock_timestamp()
 WHERE tenant_id=$1 AND job_id=$2 AND finished_at IS NULL`,
		j.tenant, j.id, string(state), reason, result, r.task, r.conversation)
	if err != nil {
		return err
	}
	j.committed(func() { telemetry.RoundEnded(string(state)) })
	return j.finish(ctx, tx, "completed")
}

func (j job) end(ctx context.Context, db *pgxpool.Pool, r *analysisRound, state analysis.State, reason string, result *analysis.Checked) error {
	_, err := j.guarded(ctx, db, r, func(tx pgx.Tx) error { return j.closeRound(ctx, tx, r, state, reason, result) })
	return err
}

func (j job) plan(ctx context.Context, db investigationDB, r *analysisRound) (investigation.SearchPlan, error) {
	sources, err := investigation.Sources(ctx, db, j.tenant, r.scope.TeamID, r.scope.SystemID)
	return investigation.SearchPlan{Tenant: j.tenant, Sources: sources, Clues: r.clues, Received: r.received,
		Limits: r.scope.Limits, SelectedID: r.report.SelectedID}, err
}

// knowledge reads the versions the actor may see now. It never holds a connection.
func (j job) knowledge(ctx context.Context, r *analysisRound, sources []investigation.Source) ([]investigation.Evidence, phrase.List) {
	// The stored scope has no environments.
	scope := investigation.NewScope(r.scope.TeamID, r.scope.SystemID, sources, r.scope.Limits)
	lookup := r.report.Lookup(scope, j.tenant, r.caseID, r.runID, r.actor, r.actor)
	if lookup == nil {
		return nil, phrase.List{}
	}
	return lookup.Resolve(ctx)
}

// ready loads what an external read needs, provided the round is still valid.
func (j job) ready(ctx context.Context, db *pgxpool.Pool, r *analysisRound) (plan investigation.SearchPlan, s spending, ok bool, err error) {
	ok, err = j.guarded(ctx, db, r, func(tx pgx.Tx) error {
		if plan, err = j.plan(ctx, tx, r); err != nil {
			return err
		}
		s, err = j.spending(ctx, tx, r)
		return err
	})
	return
}

func (j job) prepare(ctx context.Context, db *pgxpool.Pool, r *analysisRound) (bool, error) {
	plan, spent, ok, err := j.ready(ctx, db, r)
	if !ok || err != nil {
		return false, err
	}
	evidence, gaps := j.knowledge(ctx, r, plan.Sources)
	packet, manifest := analysis.BuildPacket(r.symptoms, []string{r.clues.TraceID, r.clues.TracePrefix, r.clues.Reference}, r.report, evidence, gaps.Texts, spent.allowed(plan, r.report))
	if investigation.FaultEnabled(j.tenant) {
		analysis.Inspect(ctx, analysis.Inspection{Tenant: j.tenant, Case: r.caseID, Run: r.runID, Actor: r.actor, Round: r.number}, &packet, manifest, evidence, func() bool {
			_, _, ok, err := j.ready(ctx, db, r)
			return err == nil && ok
		})
	}
	r.packet, r.manifest = &packet, manifest
	return j.guarded(ctx, db, r, func(tx pgx.Tx) error {
		return advanced(tx.Exec(ctx, `UPDATE analyses SET packet=$3,manifest=$4
 WHERE tenant_id=$1 AND job_id=$2 AND state='pending' AND packet IS NULL`, j.tenant, j.id, packet, manifest))
	})
}

func (j job) dispatch(ctx context.Context, db *pgxpool.Pool, r *analysisRound) error {
	client, err := openClient(j.tenant, r.provider)
	if err != nil {
		return j.end(ctx, db, r, analysis.Failed, "not_authorized", nil)
	}
	var storedDeadline time.Time
	// Commit unknown first: a crash from here on must never lead to a second send.
	ok, err := j.guarded(ctx, db, r, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE analyses SET state='unknown',sent_at=clock_timestamp(),
   deadline=clock_timestamp()+$3::bigint*interval '1 millisecond'
 WHERE tenant_id=$1 AND job_id=$2 AND state='pending' AND packet IS NOT NULL
 RETURNING deadline`, j.tenant, j.id, r.provider.TimeoutMs).Scan(&storedDeadline)
		if errors.Is(err, pgx.ErrNoRows) {
			return errDispatched
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE investigations SET progress='analyzing' WHERE tenant_id=$1 AND id=$2`, j.tenant, r.runID)
		return err
	})
	if !ok || err != nil {
		return err
	}
	r.state = analysis.Unknown
	traced, span := telemetry.ModelRequest(ctx, r.provider.Mode)
	// Direct sends and their optional Get share the earlier of the local
	// timeout and the persisted deadline, including time spent committing.
	deadline := time.Now().Add(time.Duration(r.provider.TimeoutMs) * time.Millisecond)
	if r.provider.Mode == analysis.ModeA2A && storedDeadline.Before(deadline) {
		deadline = storedDeadline
	}
	sending, cancel := context.WithDeadline(traced, deadline)
	receipt, err := client.Send(sending, analysis.Request{
		MessageID: r.message, Packet: *r.packet,
		AllowResultLookup: func(ctx context.Context) bool {
			ok, err := j.analyzable(ctx, db, r)
			return err == nil && ok
		},
	})
	cancel()
	switch {
	case errors.Is(err, analysis.ErrNotAccepted):
		span.End("not_accepted")
	case err != nil:
		span.End(string(analysis.Unknown))
	default:
		span.End(string(receipt.State))
	}
	if errors.Is(err, analysis.ErrNotAccepted) {
		return j.end(ctx, db, r, analysis.Failed, "not_accepted", nil)
	}
	if err != nil {
		receipt = analysis.Receipt{State: analysis.Unknown}
	}
	return j.receive(ctx, db, r, receipt)
}

func (j job) resume(ctx context.Context, db *pgxpool.Pool, r *analysisRound) error {
	if ok, err := j.guarded(ctx, db, r, func(pgx.Tx) error { return nil }); !ok || err != nil {
		return err
	}
	client, err := openClient(j.tenant, r.provider)
	if err != nil {
		return j.end(ctx, db, r, analysis.Cancelled, "stale", nil)
	}
	looking, cancel := context.WithTimeout(ctx, resumeTimeout)
	receipt, err := client.Resume(looking, r.message, r.task)
	cancel()
	if err != nil {
		receipt = analysis.Receipt{}
	}
	return j.receive(ctx, db, r, receipt)
}

func (j job) receive(ctx context.Context, db *pgxpool.Pool, r *analysisRound, receipt analysis.Receipt) error {
	r.task, r.conversation = cmp.Or(receipt.TaskID, r.task), cmp.Or(receipt.ContextID, r.conversation)
	switch receipt.State {
	case analysis.Failed:
		return j.end(ctx, db, r, analysis.Failed, "provider_failed", nil)
	case analysis.Cancelled:
		return j.end(ctx, db, r, analysis.Cancelled, "provider_cancelled", nil)
	case analysis.Completed:
		r.state = analysis.Completed
		response, err := analysis.ParseResponse(receipt.Raw)
		if err != nil {
			return j.end(ctx, db, r, analysis.Failed, "invalid_response", nil)
		}
		if response.Analysis == nil {
			return j.followup(ctx, db, r, response.Lookups)
		}
		return j.apply(ctx, db, r, *response.Analysis)
	case analysis.Running:
		r.state = analysis.Running
	}
	// A failed lookup never turns an accepted task back into an unknown one.
	return j.hold(ctx, db, r)
}

// hold releases the job until the next lookup, or ends the round at its deadline.
func (j job) hold(ctx context.Context, db *pgxpool.Pool, r *analysisRound) error {
	_, err := j.guarded(ctx, db, r, func(tx pgx.Tx) error {
		var expired bool
		err := tx.QueryRow(ctx, `UPDATE analyses SET state=$3,task_id=nullif($4,''),context_id=nullif($5,'')
 WHERE tenant_id=$1 AND job_id=$2 AND finished_at IS NULL RETURNING deadline<=clock_timestamp()`,
			j.tenant, j.id, string(r.state), r.task, r.conversation).Scan(&expired)
		if err != nil {
			return err
		}
		if r.state == analysis.Running && expired {
			return j.closeRound(ctx, tx, r, analysis.Failed, "timeout", nil)
		}
		// A chat completion cannot be looked up, so waiting would not resolve it.
		if r.state == analysis.Unknown && (expired || r.provider.Mode == analysis.ModeLLM) {
			return j.closeRound(ctx, tx, r, analysis.Unknown, "", nil)
		}
		if err = j.finish(ctx, tx, "pending"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE jobs SET run_at=least(a.deadline,
   clock_timestamp()+greatest(interval '1 second',least(interval '10 seconds',(clock_timestamp()-a.sent_at)/2)))
 FROM analyses a WHERE jobs.tenant_id=$1 AND jobs.id=$2 AND (a.tenant_id,a.job_id)=(jobs.tenant_id,jobs.id)`, j.tenant, j.id)
		return err
	})
	return err
}

// apply keeps only conclusions whose evidence the actor can still read unchanged.
func (j job) apply(ctx context.Context, db *pgxpool.Pool, r *analysisRound, a analysis.Analysis) (err error) {
	ctx, span := telemetry.ApplyResult(ctx)
	defer func() { span.End(result(err)) }()
	plan, _, ok, err := j.ready(ctx, db, r)
	if !ok || err != nil {
		return err
	}
	current := map[string]string{}
	for _, e := range r.report.Evidence {
		current[e.ID] = analysis.DigestOf(e)
	}
	for _, c := range r.manifest.Evidence {
		if c.Kind == "location" {
			evidence, _ := j.knowledge(ctx, r, plan.Sources)
			for _, e := range evidence {
				current[e.ID] = analysis.DigestOf(e)
			}
			break
		}
	}
	checked, _ := analysis.Filter(analysis.Checked{Analysis: a}, r.manifest, func(c analysis.Citation) bool {
		digest, ok := current[c.EvidenceID]
		return ok && digest == c.Digest
	})
	checked.Analysis = analysis.Rank(checked.Analysis, r.manifest)
	return j.end(ctx, db, r, analysis.Completed, "", &checked)
}

type spentQuery struct {
	source  string
	version int64
	hash    [32]byte
}

// spending covers every revision and provider of the case.
type spending struct {
	seen   map[spentQuery]bool
	rounds int
	// The previous round could not run any lookup, so the agent may not ask again.
	stalled bool
}

func (j job) spending(ctx context.Context, tx pgx.Tx, r *analysisRound) (spending, error) {
	s := spending{seen: map[spentQuery]bool{}}
	err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE lookups @> '[{"outcome":"executed"}]'),
   coalesce(bool_or(run_id=$3 AND round=$4-1 AND NOT lookups @> '[{"outcome":"executed"}]'),false)
 FROM analyses WHERE tenant_id=$1 AND case_id=$2`, j.tenant, r.caseID, r.runID, r.number).Scan(&s.rounds, &s.stalled)
	if err != nil {
		return s, err
	}
	rows, err := tx.Query(ctx, `SELECT source_id,source_version,query_hash FROM investigation_queries
 WHERE tenant_id=$1 AND case_id=$2 AND phase='followup'`, j.tenant, r.caseID)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var q spentQuery
		var hash []byte
		if err := rows.Scan(&q.source, &q.version, &hash); err != nil {
			return s, err
		}
		copy(q.hash[:], hash)
		s.seen[q] = true
	}
	return s, rows.Err()
}

// admit returns the queries that are new and within budget, with one outcome per request.
func (s spending) admit(plan investigation.SearchPlan, report investigation.Report, requests []investigation.Followup) ([]investigation.PlannedQuery, []string) {
	outcomes := slices.Repeat([]string{"duplicate"}, len(requests))
	left := plan.Limits.MaxCalls - report.Calls
	if report.Exhausted(plan.Limits) || s.rounds >= plan.Limits.MaxRounds {
		left = 0
	}
	var admitted []investigation.PlannedQuery
	planned, _ := plan.PlanFollowup(report, requests)
	for _, q := range planned {
		switch {
		case s.seen[spentQuery{q.Source.ID, q.Source.Version, q.Hash}]:
		case len(admitted) < left:
			admitted = append(admitted, q)
			outcomes[q.Request] = "executed"
		case outcomes[q.Request] == "duplicate":
			outcomes[q.Request] = "exhausted"
		}
	}
	return admitted, outcomes
}

// allowed offers only kinds that would lead to a new query now.
// The knowledge adapter already returns symbols and calls in one read.
func (s spending) allowed(plan investigation.SearchPlan, report investigation.Report) []string {
	kinds := []string{}
	if s.stalled {
		return kinds
	}
	for _, kind := range []string{"trace", "correlation", "request", "transaction", "message", "service"} {
		var requests []investigation.Followup
		for _, e := range report.Evidence {
			if e.Kind == "event" {
				requests = append(requests, investigation.Followup{Kind: kind, EvidenceID: e.ID})
			}
		}
		if queries, _ := s.admit(plan, report, requests); len(queries) > 0 {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

func (j job) followup(ctx context.Context, db *pgxpool.Pool, r *analysisRound, lookups []analysis.Lookup) error {
	if len(r.packet.AllowedLookups) == 0 {
		return j.end(ctx, db, r, analysis.Failed, "lookup_not_allowed", nil)
	}
	var plan investigation.SearchPlan
	var queries []investigation.PlannedQuery
	ok, err := j.guarded(ctx, db, r, func(tx pgx.Tx) error {
		var err error
		if plan, err = j.plan(ctx, tx, r); err != nil {
			return err
		}
		spent, err := j.spending(ctx, tx, r)
		if err != nil {
			return err
		}
		outcomes := make([]lookupOutcome, len(lookups))
		var requests []investigation.Followup
		var positions []int
		for i, l := range lookups {
			outcomes[i] = lookupOutcome{l.Kind, l.EvidenceID, "denied"}
			cited, known := r.manifest.Evidence[l.EvidenceID]
			if known && cited.Kind == "event" && slices.Contains(r.packet.AllowedLookups, l.Kind) {
				requests = append(requests, investigation.Followup{Kind: l.Kind, EvidenceID: cited.EvidenceID})
				positions = append(positions, i)
			}
		}
		var admitted []string
		queries, admitted = spent.admit(plan, r.report, requests)
		for i, outcome := range admitted {
			outcomes[positions[i]].Outcome = outcome
		}
		return j.reserve(ctx, tx, r, queries, outcomes)
	})
	if !ok || err != nil || len(queries) == 0 {
		return err
	}
	plan.Allowed = func(ctx context.Context) bool {
		ok, err := j.analyzable(ctx, db, r)
		return err == nil && ok
	}
	report, attempts := plan.RunFollowup(ctx, r.report, queries)
	_, err = j.guarded(ctx, db, r, func(tx pgx.Tx) error {
		for n, a := range attempts {
			_, err := tx.Exec(ctx, `UPDATE investigation_queries SET outcome=$5
 WHERE tenant_id=$1 AND run_id=$2 AND job_id=$3 AND phase='followup' AND ordinal=$4`, j.tenant, r.runID, j.id, n, a.Status)
			if err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE investigations SET report=$3 WHERE tenant_id=$1 AND id=$2`, j.tenant, r.runID, report)
		if err != nil {
			return err
		}
		return j.advance(ctx, tx, r)
	})
	return err
}

// reserve spends the calls before any query leaves. Without queries it moves on directly.
func (j job) reserve(ctx context.Context, tx pgx.Tx, r *analysisRound, queries []investigation.PlannedQuery, outcomes []lookupOutcome) error {
	err := advanced(tx.Exec(ctx, `UPDATE analyses SET state='completed',lookups=$3,task_id=nullif($4,''),context_id=nullif($5,'')
 WHERE tenant_id=$1 AND job_id=$2 AND finished_at IS NULL AND lookups IS NULL`, j.tenant, j.id, outcomes, r.task, r.conversation))
	if err != nil {
		return err
	}
	if len(queries) == 0 {
		return j.advance(ctx, tx, r)
	}
	for n, q := range queries {
		_, err := tx.Exec(ctx, `INSERT INTO investigation_queries
   (tenant_id,run_id,case_id,job_id,generation,ordinal,phase,source_id,source_version,query_hash,outcome)
 VALUES($1,$2,$3,$4,$5,$6,'followup',$7,$8,$9,$10)`, j.tenant, r.runID, r.caseID, j.id, j.generation, n,
			q.Source.ID, q.Source.Version, q.Hash[:],
			investigation.SourceStatus{SourceID: q.Source.ID, Status: "reserved", From: q.Query.From, To: q.Query.To})
		if err != nil {
			return err
		}
	}
	r.report.Calls += len(queries)
	_, err = tx.Exec(ctx, `UPDATE investigations SET report=$3 WHERE tenant_id=$1 AND id=$2`, j.tenant, r.runID, r.report)
	return err
}

// advance ends a follow-up round and queues the next one with the updated report.
func (j job) advance(ctx context.Context, tx pgx.Tx, r *analysisRound) error {
	progress, err := j.startAnalysis(ctx, tx, r.runID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE investigations SET progress=$3 WHERE tenant_id=$1 AND id=$2`, j.tenant, r.runID, progress)
	if err != nil {
		return err
	}
	return j.closeRound(ctx, tx, r, analysis.Completed, "", nil)
}
