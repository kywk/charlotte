package cases

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"charlotte/internal/identity"
	"charlotte/internal/investigation"
	"charlotte/internal/phrase"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type server struct {
	mux *http.ServeMux
	db  *pgxpool.Pool
	key []byte
}

func Register(mux *http.ServeMux, db *pgxpool.Pool) {
	s := &server{mux, db, []byte(rand.Text())}
	s.registerDrafts()
	s.registerPreferences()
	s.registerSettings()
	s.registerSources()
	s.registerRouting()
	s.registerPages()
	s.handle("GET /api/v1/cases/{id}/fault-graph", faultGraph)
	s.handle(probeRoute, nil)
	s.handle("POST /api/v1/cases/{id}/investigations/{runId}/retry", retryInvestigation)
	s.registerIncidents()
	s.registerAttachments()
	s.registerKnowledge()
	s.registerNotifications()
	s.registerMetrics()
	s.handle("POST /api/v1/cases", createCase)
	s.handle("GET /api/v1/cases", listCases)
	s.handle("GET /api/v1/cases/summary", summarizeCases)
	s.handle("GET /api/v1/cases/{id}", getCase)
	s.handle("POST /api/v1/cases/{id}/actions", changeCase)
	s.handle("POST /api/v1/cases/{id}/replies", changeCase)
	s.handle("POST /api/v1/cases/batch-assign", batchAssign)
	s.handle("POST /api/v1/cases/{id}/repair-checks", repairCheck)
	s.handle("POST /api/v1/cases/{id}/analysis-feedback", analysisFeedback)
	s.handle("POST /api/v1/cases/{id}/investigations", supplement)
	s.handle("GET /api/v1/cases/{id}/investigations", investigations)
	s.handle("GET /api/v1/cases/{id}/investigations/{runId}", investigations)
}

type request struct {
	ctx     context.Context
	tx      pgx.Tx
	actor   identity.Actor
	lookup  *investigation.Lookup
	project func([]investigation.Evidence, phrase.List)
	// Set by a read that needs an outside answer before it can run again.
	fetch        func()
	vector       *queryVector
	r            *http.Request
	body, key    []byte
	now          time.Time
	cachedPolicy *policyView
	// Runs once the transaction has ended, whatever its outcome.
	after func()
	// Replaces the JSON response after a successful transaction.
	send func(http.ResponseWriter)
}
type result struct {
	status  int
	data    any
	version int64
}
type failure struct {
	status int
	code   string
}

func (f failure) Error() string          { return f.code }
func fail(status int, code string) error { return failure{status, code} }

func (q *request) decode(v any) error {
	d := json.NewDecoder(bytes.NewReader(q.body))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return fail(400, "invalid_json")
	}
	return nil
}

func (q *request) match(version int64) error {
	if len(q.r.Header.Values("If-Match")) != 1 {
		return fail(400, "version_required")
	}
	if q.r.Header.Get("If-Match") != fmt.Sprintf(`"%d"`, version) {
		return fail(412, "version_conflict")
	}
	return nil
}

func (q *request) cursor(last string) string {
	filters := q.r.URL.Query()
	filters.Del("cursor")
	mac := hmac.New(sha256.New, q.key)
	_ = json.NewEncoder(mac).Encode([]any{q.actor, q.r.URL.Path, filters.Encode(), last})
	return base64.RawURLEncoding.EncodeToString(append(mac.Sum(nil), last...))
}

func (q *request) page() (string, int, error) {
	v := q.r.URL.Query()
	limit := 50
	if v.Has("limit") {
		n, err := strconv.Atoi(v.Get("limit"))
		if err != nil || len(v["limit"]) != 1 || n < 1 || n > 200 {
			return "", 0, fail(400, "invalid_limit")
		}
		limit = n
	}
	if !v.Has("cursor") {
		return "", limit, nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(v.Get("cursor"))
	if err != nil || len(raw) <= sha256.Size || len(v["cursor"]) != 1 {
		return "", 0, fail(400, "invalid_cursor")
	}
	after := string(raw[sha256.Size:])
	if !hmac.Equal([]byte(q.cursor(after)), []byte(v.Get("cursor"))) {
		return "", 0, fail(400, "invalid_cursor")
	}
	return after, limit, nil
}

type handler func(*request) (result, error)

// permitted checks the grant for a whole resource. Handlers then apply team,
// case and ownership scope.
func permitted(a identity.Actor, path string, write bool) bool {
	has := func(grant string) bool { return slices.Contains(a.Permissions, grant) }
	resource, rest, _ := strings.Cut(strings.TrimPrefix(path, "/api/v1/"), "/")
	switch resource {
	case "routing":
		return has("members:manage")
	case "me":
		// Every active member owns their preferences, whatever their other grants.
		return path == preferencesPath
	case "log-sources":
		return has("sources:manage")
	case "audit":
		return has("audit:read")
	case "deliveries":
		return has("members:manage")
	case "metrics":
		return has("cases:read") && has("metrics:read")
	case "notifications":
		// Marking one's own notice as read changes no case.
		return has("cases:read")
	case "knowledge":
		if strings.HasSuffix(rest, "/reviews") {
			return has("knowledge:review")
		}
		if !write && has("knowledge:review") {
			return true
		}
	case "settings":
		if has("members:manage") {
			return true
		}
		if !slices.Contains(a.Roles, "support_lead") {
			return false
		}
	}
	return has("cases:read") && (!write || has("cases:write"))
}

type storedOnly struct{}

// StoredOnly marks a read whose caller drops version evidence anyway, so the
// answer does not wait for the external lookup.
func StoredOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, storedOnly{}, true)
}

func (s *server) handle(pattern string, run handler) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		a, ok := identity.Authenticate(s.db, w, r)
		if !ok {
			return
		}
		if r.Method == http.MethodHead {
			r = r.Clone(r.Context())
			r.Method = http.MethodGet
		}
		write := r.Method != http.MethodGet
		ok = permitted(a, r.URL.Path, write)
		if !ok {
			identity.Problem(w, 403, "forbidden")
			return
		}
		q := &request{ctx: r.Context(), r: r, actor: a, key: s.key}
		handler := run
		var refused error
		if pattern == probeRoute {
			handler = s.prepareProbe(q)
		} else if pattern == uploadRoute {
			handler, refused = s.prepareUpload(w, q)
			defer func() {
				if q.after != nil {
					q.after()
				}
			}()
		} else if write && r.Method != http.MethodDelete {
			typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
			q.body = bytes.TrimSpace(b)
			if err != nil || typ != "application/json" || !utf8.Valid(q.body) || !json.Valid(q.body) || q.body[0] != '{' {
				identity.Problem(w, 400, "invalid_json")
				return
			}
		}
		var res result
		process := func(tx pgx.Tx) error {
			if refused != nil {
				return refused
			}
			q.tx = tx
			// Lock membership until commit. Concurrent administrative revocation
			// must either precede this check or follow the whole operation.
			var active bool
			err := tx.QueryRow(q.ctx, `SELECT active AND version=$3 FROM memberships
     WHERE tenant_id=$1 AND id=$2 FOR SHARE`, a.TenantID, a.MemberID, a.Version).Scan(&active)
			if err != nil {
				return err
			}
			if !active {
				return fail(401, "unauthenticated")
			}
			q.now = time.Now().UTC().Truncate(time.Microsecond)
			if write {
				res, err = q.execute(pattern, handler)
			} else {
				res, err = run(q)
			}
			return err
		}
		var extra []investigation.Evidence
		var gaps phrase.List
		err := pgx.BeginFunc(q.ctx, s.db, process)
		if err == nil && !write && q.lookup != nil && r.Context().Value(storedOnly{}) == nil {
			// Do not retain the case lock or a DB connection during the external read.
			request := q.lookup
			extra, gaps = request.Resolve(q.ctx)
			q.lookup, q.project = nil, nil
			err = pgx.BeginFunc(q.ctx, s.db, process)
			if err == nil && !reflect.DeepEqual(request, q.lookup) {
				extra, gaps = nil, phrase.List{}
			}
		}
		if err == nil && !write && q.fetch != nil {
			// Always read again: access may have changed during the external call.
			q.fetch()
			q.fetch = nil
			err = pgx.BeginFunc(q.ctx, s.db, process)
		}
		if err == nil && q.project != nil {
			q.project(extra, gaps)
		}
		if err != nil {
			var f failure
			switch {
			case errors.As(err, &f):
				identity.Problem(w, f.status, f.code)
			case errors.Is(err, pgx.ErrNoRows):
				identity.Problem(w, 404, "not_found")
			default:
				identity.Problem(w, 503, "unavailable")
			}
			return
		}
		if page, ok := res.data.(pageRecord); ok && page.State == "claimed" && page.ClaimedAt != nil {
			telemetry.PageElapsed("claimed", page.ClaimedAt.Sub(page.Confirmed))
		}
		if q.send != nil {
			q.send(w)
			return
		}
		if res.version > 0 || r.URL.Path == "/api/v1/settings" || r.URL.Path == preferencesPath {
			w.Header().Set("ETag", fmt.Sprintf(`"%d"`, res.version))
		}
		identity.Respond(w, res.status, res.data)
	})
}

type receipt struct {
	Status        int
	Data          json.RawMessage
	Version       int64
	MemberVersion int64
}

func (q *request) operationKey() (string, error) {
	key := q.r.Header.Get("Idempotency-Key")
	if len(q.r.Header.Values("Idempotency-Key")) != 1 || !intakeID.MatchString(key) {
		return "", fail(400, "invalid_key")
	}
	return key, nil
}

// The transaction lock also serializes the first use of a key, when no
// operation_keys row exists yet. A rollback releases both reservation and work.
func (q *request) execute(pattern string, run handler) (result, error) {
	a := q.actor
	key, err := q.operationKey()
	if err != nil {
		return result{}, err
	}
	h := sha256.New()
	_, _ = h.Write([]byte(q.r.URL.Path))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(q.r.Header.Get("If-Match")))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(q.body)
	hash := h.Sum(nil)
	args := []any{a.TenantID, a.UserID, pattern, key}
	if _, err := q.tx.Exec(q.ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", fmt.Sprint(args)); err != nil {
		return result{}, err
	}
	var previous []byte
	var saved receipt
	err = q.tx.QueryRow(q.ctx, `SELECT request_hash,result FROM operation_keys
 WHERE tenant_id=$1 AND principal_id=$2 AND operation=$3 AND key=$4`, args...).Scan(&previous, &saved)
	if err == nil {
		if !bytes.Equal(previous, hash[:]) {
			return result{}, fail(409, "key_conflict")
		}
		if saved.MemberVersion != a.Version {
			return result{}, fail(403, "permission_changed")
		}
		// Recheck current scope even when replaying an earlier snapshot.
		var data struct {
			ID      string
			Record  struct{ ID string }
			CaseID  string
			CaseIDs []string
			// Set when the receipt holds a reference instead of the answer.
			ArticleID string
			// Set when the receipt only says that preferences were saved.
			Preferences bool
		}
		if len(saved.Data) > 0 && saved.Data[0] == '{' {
			if err := json.Unmarshal(saved.Data, &data); err != nil {
				return result{}, err
			}
			if data.Preferences {
				return getPreferences(q)
			}
			if data.ArticleID != "" {
				return q.replayArticle(saved, data.ArticleID)
			}
			for _, id := range append(data.CaseIDs, data.CaseID, data.Record.ID) {
				if id != "" {
					if err := q.visibleCase(id); err != nil {
						return result{}, err
					}
				}
			}
			if strings.HasPrefix(q.r.URL.Path, uploadPath) {
				if _, err := q.attachment(cmp.Or(q.r.PathValue("id"), data.ID), ""); err != nil {
					return result{}, err
				}
			}
		}
		return result{saved.Status, saved.Data, saved.Version}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return result{}, err
	}
	res, err := run(q)
	if err != nil {
		return result{}, err
	}
	answer := res.data
	if v, ok := answer.(interface{ reference() any }); ok {
		answer = v.reference()
	}
	raw, err := json.Marshal(answer)
	if err != nil {
		return result{}, err
	}
	saved = receipt{res.status, raw, res.version, a.Version}
	_, err = q.tx.Exec(q.ctx, `INSERT INTO operation_keys(tenant_id,principal_id,operation,key,request_hash,result)
 VALUES($1,$2,$3,$4,$5,$6)`, append(args, hash[:], saved)...)
	if err != nil {
		return result{}, err
	}
	_, err = q.tx.Exec(q.ctx, `INSERT INTO audit_events(tenant_id,principal_id,action,result,resource_id)
 VALUES($1,$2,$3,'success',nullif($4,''))`, a.TenantID, a.UserID, pattern, q.r.PathValue("id"))
	return res, err
}
