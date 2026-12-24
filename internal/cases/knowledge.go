package cases

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"charlotte/internal/investigation"
	"charlotte/internal/knowledge"
	"charlotte/internal/sites"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
)

const (
	maxTitle       = 200
	maxArticleText = 4000
	maxSearch      = 200
	embedQueryTime = 3 * time.Second
)

type article struct {
	ID             string     `json:"id"`
	Version        int64      `json:"version"`
	Title          string     `json:"title"`
	Symptoms       string     `json:"symptoms"`
	ConfirmedCause string     `json:"confirmedCause"`
	Solution       string     `json:"solution"`
	Audiences      []string   `json:"audiences"`
	Status         string     `json:"status"`
	CaseID         string     `json:"caseId,omitempty"`
	ReviewedAt     *time.Time `json:"reviewedAt,omitempty"`
	ReviewReason   string     `json:"reviewReason,omitempty"`
	// When a proposal is deleted unless somebody reviews it.
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	CreatedAt time.Time  `json:"-"`
	AuthorID  string     `json:"-"`
	Source    string     `json:"-"`
}

// reference keeps the text out of the receipt, which would outlive a withdrawal.
func (a article) reference() any { return map[string]string{"articleId": a.ID} }

func (s *server) registerKnowledge() {
	s.handle("GET /api/v1/knowledge", listKnowledge)
	s.handle("POST /api/v1/knowledge", proposeArticle)
	s.handle("GET /api/v1/knowledge/{id}", getArticle)
	s.handle("POST /api/v1/knowledge/{id}/reviews", reviewArticle)
}

// readableArticle hides expired articles even before they are purged. The first
// two parameters match caseScope. The fifth holds the cutoffs of both categories.
const readableArticle = `a.tenant_id=$1 AND CASE WHEN a.status='proposed'
  THEN a.created_at>=($5::timestamptz[])[2] ELSE a.reviewed_at>=($5::timestamptz[])[1] END
 AND ($4 OR a.author_id=$3 OR a.status='approved' AND (a.audiences && $2::text[]
  OR a.audiences='{*}' AND cardinality($2::text[])>0))`

const selectArticle = `SELECT a.id,a.version,a.title,a.symptoms,a.confirmed_cause,a.solution,a.audiences,a.status,
 CASE WHEN $6 AND EXISTS(SELECT FROM case_files c WHERE ` + caseScope + ` AND c.id=a.case_id) THEN a.case_id ELSE '' END,
 a.reviewed_at,
 CASE WHEN $4 OR a.author_id=$3 THEN coalesce((SELECT e.reason FROM article_events e
  WHERE (e.tenant_id,e.article_id)=(a.tenant_id,a.id) AND e.action<>'propose' ORDER BY e.version DESC LIMIT 1),'') ELSE '' END,
 CASE WHEN a.status='proposed' THEN (SELECT a.created_at+interval '24 hours'*(settings->'retentionDays'->>'proposal')::int
  FROM case_policies WHERE tenant_id=$1) END,
 a.created_at,a.author_id,coalesce(a.case_id,'')
 FROM articles a WHERE ` + readableArticle

// readerArgs fill readableArticle, and articleArgs also the rest of selectArticle.
func (q *request) readerArgs(p policy, more ...any) []any {
	return append([]any{q.actor.TenantID, q.actor.TeamIDs, q.actor.UserID,
		slices.Contains(q.actor.Permissions, "knowledge:review"),
		[]time.Time{p.cutoff("knowledge", q.now), p.cutoff("proposal", q.now)}}, more...)
}

func (q *request) articleArgs(p policy, more ...any) []any {
	return append(q.readerArgs(p, slices.Contains(q.actor.Permissions, "cases:read")), more...)
}

func (q *request) article(id string, lock bool) (article, error) {
	p, err := q.policy()
	if err != nil {
		return article{}, err
	}
	query := selectArticle + " AND a.id=$7"
	if lock {
		query += " FOR UPDATE OF a"
	}
	rows, err := q.tx.Query(q.ctx, query, q.articleArgs(p.Settings, id)...)
	if err != nil {
		return article{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[article])
}

func getArticle(q *request) (result, error) {
	v, err := q.article(q.r.PathValue("id"), false)
	return result{200, v, v.Version}, err
}

// replayArticle answers a repeated request from what may be read now. Receipts
// from before a withdrawal no longer lead to the text.
func (q *request) replayArticle(saved receipt, id string) (result, error) {
	v, err := q.article(id, false)
	if err == nil && v.Status == "withdrawn" && v.Version != saved.Version {
		return result{}, fail(404, "not_found")
	}
	return result{saved.Status, v, v.Version}, err
}

// caseMask knows the identifiers recorded in any revision of the source case.
func (q *request) caseMask(id string) (func(string) string, error) {
	var contact string
	ids := []string{""}
	if id == "" {
		// The case was purged, so only general patterns are left.
		return knowledge.NewMask("", nil), nil
	}
	var number int64
	err := q.tx.QueryRow(q.ctx, `SELECT coalesce(intake->>'contact',''),coalesce(intake->>'externalRef',''),number
 FROM case_files WHERE tenant_id=$1 AND id=$2`, q.actor.TenantID, id).Scan(&contact, &ids[0], &number)
	if err != nil {
		return nil, err
	}
	ids = append(ids, id, fmt.Sprintf("CS-%06d", number))
	rows, err := q.tx.Query(q.ctx, `SELECT ARRAY[coalesce(clues->>'traceId',''),coalesce(clues->>'tracePrefix',''),
 coalesce(clues->>'reference','')],coalesce(report,'{}'::jsonb) FROM investigations WHERE tenant_id=$1 AND case_id=$2`, q.actor.TenantID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var clues []string
		var report investigation.Report
		if err := rows.Scan(&clues, &report); err != nil {
			return nil, err
		}
		ids = append(ids, clues...)
		for _, phase := range []map[string]investigation.Result{report.Entries, report.Downstream} {
			for _, r := range phase {
				for _, e := range r.Events {
					ids = append(ids, e.Identifiers()...)
				}
			}
		}
	}
	return knowledge.NewMask(contact, ids), rows.Err()
}

func validText(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= limit && !strings.ContainsRune(s, 0)
}

func (q *request) audiences(teams []string) ([]string, error) {
	invalid := fail(422, "invalid_audience")
	if slices.Equal(teams, []string{"*"}) {
		return teams, nil
	}
	teams = slices.Clone(teams)
	slices.Sort(teams)
	teams = slices.Compact(teams)
	if len(teams) == 0 || slices.ContainsFunc(teams, func(id string) bool { return !intakeID.MatchString(id) }) {
		return nil, invalid
	}
	var known int
	err := q.tx.QueryRow(q.ctx, "SELECT count(*) FROM teams WHERE tenant_id=$1 AND id=ANY($2)", q.actor.TenantID, teams).Scan(&known)
	if err == nil && known != len(teams) {
		return nil, invalid
	}
	return teams, err
}

func proposeArticle(q *request) (result, error) {
	var in struct {
		CaseID         string   `json:"caseId"`
		Title          string   `json:"title"`
		Symptoms       string   `json:"symptoms"`
		ConfirmedCause string   `json:"confirmedCause"`
		Solution       string   `json:"solution"`
		Audiences      []string `json:"audiences"`
	}
	if err := q.decode(&in); err != nil {
		return result{}, err
	}
	if !intakeID.MatchString(in.CaseID) {
		return result{}, fail(400, "invalid_id")
	}
	if !validText(in.Title, maxTitle) || !validText(in.Symptoms, maxArticleText) || !validText(in.ConfirmedCause, maxArticleText) || !validText(in.Solution, maxArticleText) {
		return result{}, fail(400, "invalid_article")
	}
	f, err := q.load(in.CaseID, false)
	if err != nil {
		return result{}, err
	}
	if f.Status != "resolved" && f.Status != "closed" {
		return result{}, fail(409, "case_not_resolved")
	}
	audiences, err := q.audiences(in.Audiences)
	if err != nil {
		return result{}, err
	}
	mask, err := q.caseMask(f.ID)
	if err != nil {
		return result{}, err
	}
	var id string
	err = q.tx.QueryRow(q.ctx, `INSERT INTO articles(tenant_id,case_id,author_id,title,symptoms,confirmed_cause,solution,audiences,created_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, q.actor.TenantID, f.ID, q.actor.UserID, mask(in.Title), mask(in.Symptoms),
		mask(in.ConfirmedCause), mask(in.Solution), audiences, q.now).Scan(&id)
	if err != nil {
		return result{}, err
	}
	return q.articleEvent(id, "propose", "", 201)
}

func (q *request) articleEvent(id, action, reason string, status int) (result, error) {
	_, err := q.tx.Exec(q.ctx, `INSERT INTO article_events(tenant_id,article_id,version,actor_id,at,action,reason)
 SELECT tenant_id,id,version,$3,$4,$5,nullif($6,'') FROM articles WHERE tenant_id=$1 AND id=$2`,
		q.actor.TenantID, id, q.actor.UserID, q.now, action, reason)
	if err != nil {
		return result{}, err
	}
	v, err := q.article(id, false)
	return result{status, v, v.Version}, err
}

func reviewArticle(q *request) (result, error) {
	var in struct {
		Decision     string `json:"decision"`
		Reason       string `json:"reason"`
		Deidentified bool   `json:"deidentified"`
	}
	if err := q.decode(&in); err != nil {
		return result{}, err
	}
	v, err := q.article(q.r.PathValue("id"), true)
	if err != nil {
		return result{}, err
	}
	if err = q.match(v.Version); err != nil {
		return result{}, err
	}
	next := map[string][2]string{"approve": {"proposed", "approved"}, "reject": {"proposed", "rejected"}, "withdraw": {"approved", "withdrawn"}}
	step, ok := next[in.Decision]
	if !ok {
		return result{}, fail(400, "invalid_decision")
	}
	if !validText(in.Reason, maxArticleText) {
		return result{}, fail(400, "reason_required")
	}
	if v.AuthorID == q.actor.UserID {
		return result{}, fail(403, "self_review")
	}
	if v.Status != step[0] {
		return result{}, fail(409, "invalid_transition")
	}
	if in.Decision == "approve" && !in.Deidentified {
		return result{}, fail(422, "deidentification_required")
	}
	mask, err := q.caseMask(v.Source)
	if err != nil {
		return result{}, err
	}
	var job *int64
	if in.Decision == "approve" {
		if err = q.tx.QueryRow(q.ctx, "INSERT INTO jobs(tenant_id,kind,traceparent) VALUES($1,'embed_article',$2) RETURNING id", q.actor.TenantID, telemetry.Traceparent(q.ctx)).Scan(&job); err != nil {
			return result{}, err
		}
	}
	_, err = q.tx.Exec(q.ctx, `UPDATE articles SET status=$3,version=version+1,reviewed_at=$4,embedding=NULL,embedding_ref=NULL,
 job_id=coalesce($5,job_id) WHERE tenant_id=$1 AND id=$2`, q.actor.TenantID, v.ID, step[1], q.now, job)
	if err != nil {
		return result{}, err
	}
	return q.articleEvent(v.ID, in.Decision, mask(in.Reason), 200)
}

// embedAgain queues the approved articles after the administrator saved a
// vector model. The worker skips those that already have its vector.
func (q *request) embedAgain() error {
	_, err := q.tx.Exec(q.ctx, `UPDATE jobs j SET status='pending',run_at=now() FROM articles a
 WHERE a.tenant_id=$1 AND a.status='approved' AND (j.tenant_id,j.id)=(a.tenant_id,a.job_id) AND j.status<>'running'`, q.actor.TenantID)
	return err
}

func listKnowledge(q *request) (result, error) {
	after, limit, err := q.page()
	if err != nil {
		return result{}, err
	}
	p, err := q.policy()
	if err != nil {
		return result{}, err
	}
	v := q.r.URL.Query()
	status, text := v.Get("status"), strings.TrimSpace(v.Get("q"))
	if status != "" && !slices.Contains([]string{"proposed", "approved", "rejected", "withdrawn"}, status) {
		return result{}, fail(400, "invalid_status")
	}
	if utf8.RuneCountInString(text) > maxSearch {
		return result{}, fail(400, "invalid_query")
	}
	if text != "" {
		return q.searchArticles(p.Settings, text, status, limit)
	}
	var before *time.Time
	var last string
	if after != "" {
		at, id, _ := strings.Cut(after, " ")
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return result{}, fail(400, "invalid_cursor")
		}
		before, last = &t, id
	}
	rows, err := q.tx.Query(q.ctx, selectArticle+` AND ($7='' OR a.status=$7)
 AND ($8::timestamptz IS NULL OR (a.created_at,a.id)<($8,$9)) ORDER BY a.created_at DESC,a.id DESC LIMIT $10`,
		q.articleArgs(p.Settings, status, before, last, limit+1)...)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[article])
	if err != nil {
		return result{}, err
	}
	page := map[string]any{}
	if len(items) > limit {
		items = items[:limit]
		end := items[limit-1]
		page["nextCursor"] = q.cursor(end.CreatedAt.UTC().Format(time.RFC3339Nano) + " " + end.ID)
	}
	page["items"] = items
	return result{status: 200, data: page}, nil
}

// searchArticles never surfaces an unreviewed article unless its status is asked
// for. Every ranking only sees articles the reader may open.
func (q *request) searchArticles(p policy, text, status string, limit int) (result, error) {
	status = cmp.Or(status, "approved")
	// Stored text is masked the same way, so nothing is lost for the literal search.
	text = knowledge.NewMask("", nil)(text)
	type hit struct {
		id    string
		score float64
	}
	rows, err := q.tx.Query(q.ctx, `SELECT a.id,concat_ws(E'\n',a.title,a.symptoms,a.confirmed_cause,a.solution)
 FROM articles a WHERE `+readableArticle+` AND a.status=$6 ORDER BY a.reviewed_at DESC,a.id`, q.readerArgs(p, status)...)
	if err != nil {
		return result{}, err
	}
	var hits []hit
	literal := knowledge.NewQuery(text)
	var id, content string
	_, err = pgx.ForEachRow(rows, []any{&id, &content}, func() error {
		if score := literal.Score(content); score > 0 {
			hits = append(hits, hit{id, score})
		}
		return nil
	})
	if err != nil {
		return result{}, err
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(b.score, a.score) })
	var words []string
	for _, h := range hits {
		words = append(words, h.id)
	}
	var near []string
	if status == "approved" {
		if near, err = q.nearArticles(p, text); err != nil {
			return result{}, err
		}
	}
	ids := knowledge.Fuse(words, near)
	ids = ids[:min(limit, len(ids))]
	rows, err = q.tx.Query(q.ctx, selectArticle+" AND a.id=ANY($7) ORDER BY array_position($7,a.id)", q.articleArgs(p, ids)...)
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[article])
	return result{status: 200, data: map[string]any{"items": items}}, err
}

type queryVector struct{ ref, value string }

// nearArticles ranks by meaning. The first pass only asks for the vector of the
// query, which is fetched between two transactions.
func (q *request) nearArticles(p policy, text string) ([]string, error) {
	if p.KnowledgeRef == "" {
		return nil, nil
	}
	site, err := sites.Find(sites.Embedding, q.actor.TenantID, p.KnowledgeRef)
	if err != nil {
		return nil, nil
	}
	ref := knowledge.Ref(site)
	if q.vector == nil {
		var any bool
		err := q.tx.QueryRow(q.ctx, `SELECT EXISTS(SELECT FROM articles a WHERE `+readableArticle+`
 AND a.status='approved' AND a.embedding_ref=$6)`, q.readerArgs(p, ref)...).Scan(&any)
		if any {
			q.fetch = func() {
				ctx, cancel := context.WithTimeout(q.ctx, embedQueryTime)
				defer cancel()
				// On failure the value stays empty and only the literal ranking is left.
				value, _ := knowledge.Embed(ctx, site, text)
				q.vector = &queryVector{ref, value}
			}
		}
		return nil, err
	}
	if q.vector.value == "" || q.vector.ref != ref {
		return nil, nil
	}
	rows, err := q.tx.Query(q.ctx, `SELECT a.id,(a.embedding OPERATOR(public.<=>) $7::text::public.vector)::float8
 FROM articles a WHERE `+readableArticle+` AND a.status='approved' AND a.embedding_ref=$6
 ORDER BY 2,a.id LIMIT 200`, q.readerArgs(p, ref, q.vector.value)...)
	if err != nil {
		return nil, err
	}
	var near []string
	var id string
	var distance float64
	_, err = pgx.ForEachRow(rows, []any{&id, &distance}, func() error {
		if distance <= knowledge.MaxDistance {
			near = append(near, id)
		}
		return nil
	})
	return near, err
}
