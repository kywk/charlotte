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

func describeRun(data map[string]any, progress string) {
	switch progress {
	case "waiting_clues":
		data["nextStep"] = "請補充完整追蹤碼，或提供畫面追蹤碼、錯誤碼其中之一及事發時間。"
	case "searching":
		data["nextStep"] = "正在查詢獲准的日誌來源。"
	case "awaiting_candidate":
		data["nextStep"] = "請核對操作時間、參照編號與候選依據，確認後再追查下游。"
	case "verifying":
		data["nextStep"] = "正在核對事發版本與程式位置，可先查看事件時間線。"
	case "analyzing":
		data["nextStep"] = "正在分析已取得的證據，可先查看事件時間線。"
	case "insufficient":
		data["nextStep"] = "未找到可確認的操作，請補充時間或其他線索。"
	case "failed":
		data["nextStep"] = "調查已失效，請確認案件權限及來源設定後重查。"
	case "completed":
		data["nextStep"] = "請開啟調查核對可用證據，再決定如何回覆。"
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
		if input.Clues != (Clues{}) {
			return result{}, fail(422, "mixed_selection")
		}
		return q.confirm(&f, input.Previous, input.Candidate, input.Reason)
	}
	c := f.Intake.Clues
	if input.Previous != "" {
		err = q.tx.QueryRow(q.ctx, `SELECT CASE WHEN purged_at IS NULL THEN clues ELSE $4 END FROM investigations WHERE tenant_id=$1 AND case_id=$2 AND id=$3`,
			q.actor.TenantID, f.ID, input.Previous, c).Scan(&c)
		if err != nil {
			return result{}, err
		}
	}
	add := input.Clues
	if add.OccurredAt != "" {
		c.OriginalTime, c.TimeZone = add.OriginalTime, add.TimeZone
	}
	f.Intake.Clues = Clues{TraceID: cmp.Or(add.TraceID, c.TraceID), TracePrefix: cmp.Or(add.TracePrefix, c.TracePrefix),
		ErrorCode: cmp.Or(add.ErrorCode, c.ErrorCode), CallerAnswer: cmp.Or(add.CallerAnswer, c.CallerAnswer), Message: cmp.Or(add.Message, c.Message), OccurredAt: cmp.Or(add.OccurredAt, c.OccurredAt),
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
		return q.projectRun(id, runID)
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
