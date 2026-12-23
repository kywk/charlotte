package cases

import (
	"crypto/rand"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

type Draft struct {
	ID          string       `json:"id"`
	Version     int64        `json:"version"`
	Input       Intake       `json:"input"`
	Attachments []Attachment `json:"attachments"`
}

type draftPage struct {
	Items      []Draft `json:"items"`
	NextCursor string  `json:"nextCursor,omitempty"`
}

func (s *server) registerDrafts() {
	s.handle("POST /api/v1/intake/parse", parseIntakeRequest)
	s.handle("GET /api/v1/drafts", listDrafts)
	s.handle("POST /api/v1/drafts", createDraft)
	s.handle("GET /api/v1/drafts/{id}", draftByID)
	s.handle("PUT /api/v1/drafts/{id}", draftByID)
	s.handle("DELETE /api/v1/drafts/{id}", draftByID)
}

func listDrafts(q *request) (result, error) {
	after, limit, err := q.page()
	if err != nil {
		return result{}, err
	}
	rows, err := q.tx.Query(q.ctx, `SELECT id,version,input FROM drafts
 WHERE tenant_id=$1 AND principal_id=$2 AND id>$3 ORDER BY id LIMIT $4`,
		q.actor.TenantID, q.actor.UserID, after, limit+1)
	if err != nil {
		return result{}, err
	}
	defer rows.Close()
	page := draftPage{Items: make([]Draft, 0, limit)}
	for rows.Next() {
		if len(page.Items) == limit {
			page.NextCursor = q.cursor(page.Items[limit-1].ID)
			break
		}
		var d Draft
		if err := rows.Scan(&d.ID, &d.Version, &d.Input); err != nil {
			return result{}, err
		}
		page.Items = append(page.Items, d)
	}
	if err := rows.Err(); err != nil {
		return result{}, err
	}
	rows.Close()
	ids := make([]string, len(page.Items))
	for i, d := range page.Items {
		ids[i] = d.ID
	}
	attached, err := q.attached("draft_id", ids...)
	if err != nil {
		return result{}, err
	}
	for i, d := range page.Items {
		page.Items[i].Attachments = attached[d.ID]
	}
	return result{status: 200, data: page}, nil
}

func decodeDraft(q *request, d *Draft) error {
	var input Intake
	if err := q.decode(&input); err != nil {
		return err
	}
	if err := validateIntake(input, false); err != nil {
		return err
	}
	d.Input = input
	return nil
}

func createDraft(q *request) (result, error) {
	d := Draft{ID: rand.Text(), Version: 1, Attachments: []Attachment{}}
	if err := decodeDraft(q, &d); err != nil {
		return result{}, err
	}
	_, err := q.tx.Exec(q.ctx, `INSERT INTO drafts(tenant_id,principal_id,id,version,input,updated_at)
 VALUES($1,$2,$3,$4,$5,$6)`, q.actor.TenantID, q.actor.UserID, d.ID, d.Version, d.Input, q.now)
	if err != nil {
		return result{}, err
	}
	return result{status: 201, data: d, version: d.Version}, nil
}

const draftOwner = ` WHERE tenant_id=$1 AND principal_id=$2 AND id=$3`

func draftByID(q *request) (result, error) {
	d := Draft{ID: q.r.PathValue("id")}
	if !intakeID.MatchString(d.ID) {
		return result{}, fail(400, "invalid_id")
	}
	tenant, owner := q.actor.TenantID, q.actor.UserID
	query := "SELECT version,input FROM drafts" + draftOwner
	if q.r.Method != http.MethodGet {
		query += " FOR UPDATE"
	}
	err := q.tx.QueryRow(q.ctx, query, tenant, owner, d.ID).Scan(&d.Version, &d.Input)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, fail(404, "not_found")
	}
	if err != nil {
		return result{}, err
	}
	if q.r.Method != http.MethodDelete {
		attached, err := q.attached("draft_id", d.ID)
		if err != nil {
			return result{}, err
		}
		d.Attachments = attached[d.ID]
	}
	if q.r.Method == http.MethodGet {
		return result{status: 200, data: d, version: d.Version}, nil
	}
	if err := q.match(d.Version); err != nil {
		return result{}, err
	}
	if q.r.Method == http.MethodDelete {
		return result{status: 204}, q.dropDraft(d.ID)
	}
	if err := decodeDraft(q, &d); err != nil {
		return result{}, err
	}
	err = q.tx.QueryRow(q.ctx, `UPDATE drafts SET input=$4,updated_at=$5,version=version+1`+draftOwner+" RETURNING version", tenant, owner, d.ID, d.Input, q.now).Scan(&d.Version)
	if err != nil {
		return result{}, err
	}
	return result{status: 200, data: d, version: d.Version}, nil
}
