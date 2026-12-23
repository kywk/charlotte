package identity

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type memberChange struct {
	PrincipalID *string   `json:"principalId"`
	TeamIDs     *[]string `json:"teamIds"`
	Roles       *[]string `json:"roles"`
	Active      *bool     `json:"active"`
}

func (c *memberChange) validate(create bool) bool {
	if create && (c.PrincipalID == nil || c.TeamIDs == nil || c.Roles == nil || c.Active == nil) {
		return false
	}
	if c.PrincipalID == nil && c.TeamIDs == nil && c.Roles == nil && c.Active == nil {
		return false
	}
	if c.PrincipalID != nil && !memberIdentifier.MatchString(*c.PrincipalID) {
		return false
	}
	if c.Roles != nil && len(*c.Roles) == 0 {
		return false
	}
	// V1 stores sets and checks role and team existence through foreign keys.
	for _, ids := range []*[]string{c.TeamIDs, c.Roles} {
		if ids == nil {
			continue
		}
		for _, id := range *ids {
			if !memberIdentifier.MatchString(id) {
				return false
			}
		}
		slices.Sort(*ids)
		*ids = slices.Compact(*ids)
	}
	return true
}

func (s *Server) writeMember(w http.ResponseWriter, r *http.Request) {
	a, ok := s.authenticated(w, r)
	if !ok || !canManageMembers(w, a) {
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(r.Header.Values("Idempotency-Key")) != 1 || !memberIdentifier.MatchString(key) {
		problem(w, 400, "invalid_idempotency_key")
		return
	}
	create := r.Method == http.MethodPost
	id := r.PathValue("id")
	op, status, match := "createMember", 201, ""
	if !create {
		op, status, match = "updateMember", 200, r.Header.Get("If-Match")
		if !memberIdentifier.MatchString(id) || match == "" || len(r.Header.Values("If-Match")) != 1 {
			problem(w, 400, "invalid_precondition")
			return
		}
	}
	var change memberChange
	if !decode(w, r, &change) {
		return
	}
	if !change.validate(create) {
		problem(w, 400, "invalid_member")
		return
	}
	payload, _ := json.Marshal([]any{id, match, change})
	hash := sha256.Sum256(payload)
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		problem(w, 503, "unavailable")
		return
	}
	defer tx.Rollback(ctx)

	// Lock in a consistent order for reciprocal edits. The actor lock also
	// serializes operation-key lookups for the same principal.
	valid, err := lockMemberActor(ctx, tx, a, id)
	if err != nil {
		problem(w, 503, "unavailable")
		return
	}
	if !valid {
		problem(w, 403, "forbidden")
		return
	}

	var previous []byte
	var m memberRecord
	err = tx.QueryRow(ctx, `SELECT request_hash,result FROM operation_keys
 WHERE tenant_id=$1 AND principal_id=$2 AND operation=$3 AND key=$4`,
		a.TenantID, a.UserID, op, key).Scan(&previous, &m)
	if err == nil {
		if !bytes.Equal(previous, hash[:]) {
			problem(w, 409, "idempotency_conflict")
			return
		}
		sendMember(w, status, m)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		problem(w, 503, "unavailable")
		return
	}

	if !create {
		m, err = scanMember(tx.QueryRow(ctx, memberSelect+" AND m.id=$2 FOR UPDATE OF m", a.TenantID, id))
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 404, "not_found")
			return
		}
		if err != nil {
			problem(w, 503, "unavailable")
			return
		}
		if match != memberTag(m.Version) {
			problem(w, 412, "version_conflict")
			return
		}
	}
	if err = change.save(ctx, tx, a.TenantID, &m); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				problem(w, 409, "member_conflict")
				return
			case "23503":
				problem(w, 400, "invalid_member")
				return
			}
		}
		problem(w, 503, "unavailable")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO operation_keys(tenant_id,principal_id,operation,key,request_hash,result)
 VALUES($1,$2,$3,$4,$5,$6)`, a.TenantID, a.UserID, op, key, hash[:], m)
	if err != nil {
		problem(w, 503, "unavailable")
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_events(tenant_id,principal_id,action,result,resource_id)
 VALUES($1,$2,$3,'success',$4)`, a.TenantID, a.UserID, op, m.ID)
	if err != nil || tx.Commit(ctx) != nil {
		problem(w, 503, "unavailable")
		return
	}
	sendMember(w, status, m)
}

func lockMemberActor(ctx context.Context, tx pgx.Tx, a Actor, target string) (bool, error) {
	rows, err := tx.Query(ctx, `SELECT id,principal_id,active,version FROM memberships
 WHERE tenant_id=$1 AND id IN ($2,$3) ORDER BY id FOR UPDATE`, a.TenantID, a.MemberID, target)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	valid := false
	for rows.Next() {
		var id, user string
		var active bool
		var version int64
		if err := rows.Scan(&id, &user, &active, &version); err != nil {
			return false, err
		}
		if id == a.MemberID {
			valid = active && user == a.UserID && version == a.Version
		}
	}
	return valid, rows.Err()
}

func (c memberChange) save(ctx context.Context, tx pgx.Tx, tenant string, m *memberRecord) error {
	if c.PrincipalID != nil {
		m.PrincipalID = *c.PrincipalID
	}
	if c.Active != nil {
		m.Active = *c.Active
	}
	if m.ID == "" {
		err := tx.QueryRow(ctx, `INSERT INTO memberships(tenant_id,principal_id,active)
 VALUES($1,$2,$3) RETURNING id,version`, tenant, m.PrincipalID, m.Active).Scan(&m.ID, &m.Version)
		if err != nil {
			return err
		}
	} else {
		err := tx.QueryRow(ctx, `UPDATE memberships SET principal_id=$3,active=$4,version=version+1
 WHERE tenant_id=$1 AND id=$2 RETURNING version`, tenant, m.ID, m.PrincipalID, m.Active).Scan(&m.Version)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM sessions WHERE tenant_id=$1 AND member_id=$2", tenant, m.ID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM access_tokens WHERE tenant_id=$1 AND member_id=$2", tenant, m.ID); err != nil {
			return err
		}
	}
	if c.TeamIDs != nil {
		m.TeamIDs = *c.TeamIDs
		if _, err := tx.Exec(ctx, "DELETE FROM member_teams WHERE tenant_id=$1 AND member_id=$2", tenant, m.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO member_teams(tenant_id,member_id,team_id)
 SELECT $1,$2,unnest($3::text[])`, tenant, m.ID, m.TeamIDs); err != nil {
			return err
		}
	}
	if c.Roles != nil {
		m.Roles = *c.Roles
		if _, err := tx.Exec(ctx, "DELETE FROM member_roles WHERE tenant_id=$1 AND member_id=$2", tenant, m.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO member_roles(tenant_id,member_id,role_id)
 SELECT $1,$2,unnest($3::text[])`, tenant, m.ID, m.Roles); err != nil {
			return err
		}
	}
	return nil
}
