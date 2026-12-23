package identity

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
)

type memberRecord struct {
	ID          string   `json:"id"`
	Version     int64    `json:"version"`
	PrincipalID string   `json:"principalId"`
	Active      bool     `json:"active"`
	TeamIDs     []string `json:"teamIds"`
	Roles       []string `json:"roles"`
}

type memberChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

const memberSelect = `
 SELECT m.id,m.version,m.principal_id,m.active,
 ARRAY(SELECT team_id FROM member_teams WHERE tenant_id=m.tenant_id AND member_id=m.id ORDER BY team_id),
 ARRAY(SELECT role_id FROM member_roles WHERE tenant_id=m.tenant_id AND member_id=m.id ORDER BY role_id)
 FROM memberships m WHERE m.tenant_id=$1`

const visibleTeams = `
 SELECT id,name FROM teams WHERE tenant_id=$1 AND id>$2 AND id=ANY($3::text[])
 ORDER BY id LIMIT $4`

const visibleSystems = `
 SELECT s.id,s.name FROM systems s WHERE s.tenant_id=$1 AND s.id>$2
 AND EXISTS (SELECT 1 FROM team_systems t WHERE t.tenant_id=s.tenant_id
 AND t.system_id=s.id AND t.team_id=ANY($3::text[]))
 ORDER BY s.id LIMIT $4`

func (s *Server) registerMembers(mux *http.ServeMux) {
	// Cursors expire when the router is replaced.
	key := []byte(rand.Text())
	for _, resource := range []string{"members", "teams", "systems"} {
		mux.HandleFunc("GET /api/v1/"+resource, func(w http.ResponseWriter, r *http.Request) {
			a, ok := s.authenticated(w, r)
			if !ok {
				return
			}
			if resource == "members" && !canManageMembers(w, a) {
				return
			}
			if resource != "members" && !slices.Contains(a.Permissions, "cases:read") {
				problem(w, 403, "forbidden")
				return
			}
			s.memberPage(w, r, a, resource, key)
		})
	}
	mux.HandleFunc("GET /api/v1/members/{id}", s.getMember)
	mux.HandleFunc("POST /api/v1/members", s.writeMember)
	mux.HandleFunc("PATCH /api/v1/members/{id}", s.writeMember)
}

func canManageMembers(w http.ResponseWriter, a Actor) bool {
	if slices.Contains(a.Permissions, "members:manage") {
		return true
	}
	problem(w, 403, "forbidden")
	return false
}

func memberTag(version int64) string { return strconv.Quote(strconv.FormatInt(version, 10)) }

func sendMember(w http.ResponseWriter, status int, m memberRecord) {
	w.Header().Set("ETag", memberTag(m.Version))
	respond(w, status, m)
}

func scanMember(row pgx.Row) (m memberRecord, err error) {
	err = row.Scan(&m.ID, &m.Version, &m.PrincipalID, &m.Active, &m.TeamIDs, &m.Roles)
	return
}

func (s *Server) getMember(w http.ResponseWriter, r *http.Request) {
	a, ok := s.authenticated(w, r)
	if !ok || !canManageMembers(w, a) {
		return
	}
	id := r.PathValue("id")
	if !identifier.MatchString(id) {
		problem(w, 400, "invalid_id")
		return
	}
	m, err := scanMember(s.DB.QueryRow(r.Context(), memberSelect+" AND m.id=$2", a.TenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "not_found")
		return
	}
	if err != nil {
		problem(w, 503, "unavailable")
		return
	}
	sendMember(w, 200, m)
}

func memberCursorMAC(key []byte, a Actor, resource, last string) []byte {
	mac := hmac.New(sha256.New, key)
	sorted := func(values []string) []string {
		v := slices.Clone(values)
		slices.Sort(v)
		return v
	}
	json.NewEncoder(mac).Encode([]any{resource, a.TenantID, a.UserID, a.MemberID, a.Version,
		sorted(a.Roles), sorted(a.TeamIDs), sorted(a.Permissions), last})
	return mac.Sum(nil)
}

func (s *Server) memberPage(w http.ResponseWriter, r *http.Request, a Actor, resource string, key []byte) {
	q := r.URL.Query()
	limit := 50
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 || n > 200 || len(q["limit"]) != 1 {
			problem(w, 400, "invalid_limit")
			return
		}
		limit = n
	}
	after := ""
	if q.Has("cursor") {
		raw, err := base64.RawURLEncoding.Strict().DecodeString(q.Get("cursor"))
		if err != nil || len(raw) <= sha256.Size || len(q["cursor"]) != 1 {
			problem(w, 400, "invalid_cursor")
			return
		}
		after = string(raw[sha256.Size:])
		if !identifier.MatchString(after) || !hmac.Equal(raw[:sha256.Size], memberCursorMAC(key, a, resource, after)) {
			problem(w, 400, "invalid_cursor")
			return
		}
	}
	var items any
	var last string
	if resource == "members" {
		rows, err := s.DB.Query(r.Context(), memberSelect+" AND m.id>$2 ORDER BY m.id LIMIT $3", a.TenantID, after, limit+1)
		if err != nil {
			problem(w, 503, "unavailable")
			return
		}
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[memberRecord])
		if err != nil {
			problem(w, 503, "unavailable")
			return
		}
		if len(list) > limit {
			list = list[:limit]
			last = list[limit-1].ID
		}
		if list == nil {
			list = []memberRecord{}
		}
		items = list
	} else {
		query := visibleTeams
		if resource == "systems" {
			query = visibleSystems
		}
		rows, err := s.DB.Query(r.Context(), query, a.TenantID, after, a.TeamIDs, limit+1)
		if err != nil {
			problem(w, 503, "unavailable")
			return
		}
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[memberChoice])
		if err != nil {
			problem(w, 503, "unavailable")
			return
		}
		if len(list) > limit {
			list = list[:limit]
			last = list[limit-1].ID
		}
		if list == nil {
			list = []memberChoice{}
		}
		items = list
	}
	page := map[string]any{"items": items}
	if last != "" {
		page["nextCursor"] = base64.RawURLEncoding.EncodeToString(append(memberCursorMAC(key, a, resource, last), last...))
	}
	respond(w, 200, page)
}
