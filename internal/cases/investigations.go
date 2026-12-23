package cases

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type runRef struct {
	ID       string `json:"id"`
	CaseID   string `json:"caseId"`
	Revision int64  `json:"revision"`
	Progress string `json:"progress"`
}

func (q *request) newRun(f *file) error {
	c := f.Intake.Clues
	var job *int64
	f.Progress = "waiting_clues"
	if c.TraceID != "" || c.OccurredAt != "" && (c.TracePrefix != "" || c.ErrorCode != "") {
		f.Progress = "searching"
		err := q.tx.QueryRow(q.ctx, `INSERT INTO jobs(tenant_id,kind) VALUES($1,'synthetic_investigation') RETURNING id`, q.actor.TenantID).Scan(&job)
		if err != nil {
			return err
		}
	}
	f.Revision++
	return q.tx.QueryRow(q.ctx, `INSERT INTO investigations(tenant_id,case_id,revision,progress,clues,job_id)
 VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, q.actor.TenantID, f.ID, f.Revision, f.Progress, c, job).Scan(&f.RunID)
}

func describeRun(data map[string]any, progress string) {
	switch progress {
	case "waiting_clues":
		data["nextStep"] = "請補充完整追蹤碼，或提供畫面追蹤碼、錯誤碼其中之一及事發時間。"
	case "searching":
		data["nextStep"] = "正在執行合成調查，請稍後重新整理。"
	case "completed":
		data["nextStep"] = "請確認實際影響，再決定如何回覆。"
		data["assessment"] = map[string]any{"preliminary": true, "summary": "合成調查已完成，尚無實際日誌可判斷原因。",
			"nextSteps": []string{"向報案人確認操作結果與影響範圍。"}, "suggestedReply": "我們已受理您的回報，正在確認操作結果。"}
	}
}

func supplement(q *request) (result, error) {
	var input struct {
		Clues     Clues  `json:"clues"`
		Previous  string `json:"previousRunId"`
		Candidate string `json:"candidateId"`
		Reason    string `json:"reason"`
	}
	if err := q.decode(&input); err != nil {
		return result{}, err
	}
	f, err := q.load(q.r.PathValue("id"), true)
	if err != nil {
		return result{}, err
	}
	if err = q.match(f.Version); err != nil {
		return result{}, err
	}
	if f.Status == "resolved" || f.Status == "closed" {
		return result{}, fail(409, "invalid_transition")
	}
	if strings.TrimSpace(input.Reason) == "" || input.Clues == (Clues{}) && input.Previous == "" {
		return result{}, fail(400, "invalid_supplement")
	}
	if input.Candidate != "" {
		return result{}, fail(422, "unknown_candidate")
	}
	c := f.Intake.Clues
	if input.Previous != "" {
		err = q.tx.QueryRow(q.ctx, `SELECT clues FROM investigations WHERE tenant_id=$1 AND case_id=$2 AND id=$3`,
			q.actor.TenantID, f.ID, input.Previous).Scan(&c)
		if err != nil {
			return result{}, err
		}
	}
	add := input.Clues
	if add.OccurredAt != "" {
		c.OriginalTime, c.TimeZone = add.OriginalTime, add.TimeZone
	}
	f.Intake.Clues = Clues{TraceID: cmp.Or(add.TraceID, c.TraceID), TracePrefix: cmp.Or(add.TracePrefix, c.TracePrefix),
		ErrorCode: cmp.Or(add.ErrorCode, c.ErrorCode), Message: cmp.Or(add.Message, c.Message), OccurredAt: cmp.Or(add.OccurredAt, c.OccurredAt),
		OriginalTime: cmp.Or(add.OriginalTime, c.OriginalTime), TimeZone: cmp.Or(add.TimeZone, c.TimeZone),
		Screen: cmp.Or(add.Screen, c.Screen), Reference: cmp.Or(add.Reference, c.Reference), Service: cmp.Or(add.Service, c.Service)}
	if err = validateIntake(f.Intake, true); err != nil {
		return result{}, err
	}
	if err = q.newRun(&f); err != nil {
		return result{}, err
	}
	from := f.Status
	if from == "waiting" && f.Progress == "searching" {
		f.Status = "working"
	}
	if err = q.save(&f, from, "supplement", input.Reason, ""); err != nil {
		return result{}, err
	}
	return result{202, runRef{f.RunID, f.ID, f.Revision, f.Progress}, f.Version}, nil
}

func investigations(q *request) (result, error) {
	id := q.r.PathValue("id")
	if err := q.visibleCase(id); err != nil {
		return result{}, err
	}
	const query = `SELECT id,case_id,revision,progress FROM investigations WHERE tenant_id=$1 AND case_id=$2`
	if runID := q.r.PathValue("runId"); runID != "" {
		var r runRef
		err := q.tx.QueryRow(q.ctx, query+" AND id=$3", q.actor.TenantID, id, runID).Scan(&r.ID, &r.CaseID, &r.Revision, &r.Progress)
		if err != nil {
			return result{}, err
		}
		data := map[string]any{"run": r, "candidates": []any{}, "coverage": []any{}}
		describeRun(data, r.Progress)
		return result{status: 200, data: data}, nil
	}
	after, limit, err := q.page()
	if err != nil {
		return result{}, err
	}
	rev, _ := strconv.ParseInt(after, 10, 64)
	rows, err := q.tx.Query(q.ctx, query+" AND revision>$3 ORDER BY revision LIMIT $4", q.actor.TenantID, id, rev, limit+1)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[runRef])
	if err != nil {
		return result{}, err
	}
	page := map[string]any{}
	if len(items) > limit {
		page["nextCursor"] = q.cursor(strconv.FormatInt(items[limit-1].Revision, 10))
		items = items[:limit]
	}
	page["items"] = items
	return result{status: 200, data: page}, nil
}
