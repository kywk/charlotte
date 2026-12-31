package cases

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"charlotte/internal/files"
	"charlotte/internal/identity"
	"charlotte/internal/phrase"
	"charlotte/internal/sites"
	"charlotte/internal/telemetry"

	"github.com/jackc/pgx/v5"
)

const (
	uploadPath   = "/api/v1/attachments"
	uploadRoute  = "POST " + uploadPath
	contentRoute = "GET " + uploadPath + "/{id}/content"

	maxAttachments = 20
	uploadTimeout  = time.Minute
	// Anything longer is a document to read, not a message to parse.
	maxRecognizedText = 8192
	// PlainText is parsed locally and never leaves the deployment.
	PlainText = "text/plain"
)

type Attachment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Set once the file is purged and the name says so instead.
	NameCode  phrase.Code `json:"nameCode,omitempty"`
	MediaType string      `json:"mediaType"`
	Bytes     int64       `json:"bytes"`
	State     string      `json:"state"`
	// Whether the reader may delete it, unless its case is closed.
	Removable bool `json:"removable,omitempty"`

	owner, storeKey, creator string
	digest                   []byte
}

type ticket struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Clues  *Clues `json:"clues,omitempty"`
	// Only listed results say how and when they were asked for.
	Method    string     `json:"method,omitempty"`
	CreatedAt *time.Time `json:"createdAt,omitempty"`
}

func (s *server) registerAttachments() {
	s.handle(uploadRoute, nil)
	s.handle("GET "+uploadPath+"/{id}", func(q *request) (result, error) {
		a, err := q.attachment(q.r.PathValue("id"), "")
		return result{status: 200, data: a}, err
	})
	s.handle("DELETE "+uploadPath+"/{id}", deleteAttachment)
	s.handle(contentRoute, s.download)
	s.handle("GET "+uploadPath+"/{id}/recognitions", listRecognitions)
	s.handle("POST "+uploadPath+"/{id}/recognitions", requestRecognition)
	s.handle("GET /api/v1/jobs/{id}", getTicket)
}

// Reading applies the retention period at once instead of waiting for the purge.
const selectAttachment = `SELECT a.id,a.name,a.media_type,a.bytes,
 CASE WHEN a.created_at<$2 THEN 'expired' ELSE a.state END,
 coalesce(a.draft_id,a.case_id,''),a.store_key,a.digest,a.creator_id,a.purged_at IS NOT NULL FROM attachments a WHERE a.tenant_id=$1`

func (a *Attachment) scan(row pgx.Row) error {
	var purged bool
	err := row.Scan(&a.ID, &a.Name, &a.MediaType, &a.Bytes, &a.State, &a.owner, &a.storeKey, &a.digest, &a.creator, &purged)
	if purged {
		a.NameCode = phrase.FilePurged
	}
	return err
}

// removable lets people take back what they uploaded. On a case a lead may too.
// Nobody but its creator ever reads the attachments of a draft.
func (a Attachment) removable(by identity.Actor) bool {
	return slices.Contains(by.Permissions, "cases:write") && (a.creator == by.UserID ||
		slices.Contains(by.Roles, "support_lead") || slices.Contains(by.Roles, "engineering_lead"))
}

func (q *request) attachmentCutoff() (time.Time, error) {
	p, err := q.policy()
	return p.Settings.cutoff("attachment", q.now), err
}

// attachment finds one that the actor may read. A discarded draft leaves its
// attachments without an owner, so nobody can.
func (q *request) attachment(id, lock string) (Attachment, error) {
	var a Attachment
	if !intakeID.MatchString(id) {
		return a, fail(404, "not_found")
	}
	cutoff, err := q.attachmentCutoff()
	if err != nil {
		return a, err
	}
	err = a.scan(q.tx.QueryRow(q.ctx, selectAttachment+` AND a.id=$3 AND (a.draft_id IS NOT NULL AND a.creator_id=$4
 OR EXISTS(SELECT FROM case_files c WHERE c.tenant_id=a.tenant_id AND c.id=a.case_id AND c.team_id=ANY($5::text[])
  AND (c.system_id IS NULL OR EXISTS(SELECT FROM team_systems ts WHERE
  (ts.tenant_id,ts.team_id,ts.system_id)=(c.tenant_id,c.team_id,c.system_id))) AND `+caseKept+`)) `+lock,
		q.actor.TenantID, cutoff, id, q.actor.UserID, q.actor.TeamIDs))
	a.Removable = a.removable(q.actor)
	return a, err
}

// attached lists attachments by draft_id or case_id. Every owner gets an entry.
func (q *request) attached(column string, owners ...string) (map[string][]Attachment, error) {
	out := make(map[string][]Attachment, len(owners))
	for _, id := range owners {
		out[id] = []Attachment{}
	}
	cutoff, err := q.attachmentCutoff()
	if err != nil {
		return nil, err
	}
	rows, err := q.tx.Query(q.ctx, selectAttachment+" AND a."+column+"=ANY($3) ORDER BY a.created_at,a.id", q.actor.TenantID, cutoff, owners)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Attachment
		if err := a.scan(rows); err != nil {
			return nil, err
		}
		a.Removable = a.removable(q.actor)
		out[a.owner] = append(out[a.owner], a)
	}
	return out, rows.Err()
}

func (a Attachment) usable() error {
	switch a.State {
	case "available":
		return nil
	case "expired":
		return fail(410, "expired")
	case "blocked":
		return fail(409, "blocked")
	}
	return fail(409, "not_ready")
}

type upload struct {
	Name, MediaType, Digest, DraftID, CaseID string
	body                                     []byte
}

func readUpload(w http.ResponseWriter, r *http.Request) (upload, error) {
	var u upload
	invalid := fail(400, "invalid_upload")
	r.Body = http.MaxBytesReader(w, r.Body, files.MaxBytes+64<<10)
	form, err := r.MultipartReader()
	if err != nil {
		return u, invalid
	}
	seen := map[string]bool{}
	for {
		part, err := form.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return u, tooLarge(err, invalid)
		}
		name := part.FormName()
		if seen[name] {
			return u, invalid
		}
		seen[name] = true
		switch name {
		case "file":
			u.Name = fileName(part)
			u.body, err = io.ReadAll(io.LimitReader(part, files.MaxBytes+1))
			if err != nil {
				return u, tooLarge(err, invalid)
			}
			if len(u.body) > files.MaxBytes {
				return u, fail(413, "too_large")
			}
		case "draftId", "caseId":
			value, err := io.ReadAll(io.LimitReader(part, 129))
			if err != nil || !intakeID.Match(value) {
				return u, tooLarge(err, invalid)
			}
			if name == "draftId" {
				u.DraftID = string(value)
			} else {
				u.CaseID = string(value)
			}
		default:
			return u, invalid
		}
	}
	if !seen["file"] || seen["draftId"] == seen["caseId"] {
		return u, invalid
	}
	if u.MediaType = mediaType(u.body); u.MediaType == "" {
		return u, fail(415, "unsupported_media")
	}
	digest := sha256.Sum256(u.body)
	u.Digest = hex.EncodeToString(digest[:])
	return u, nil
}

func tooLarge(err, otherwise error) error {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return fail(413, "too_large")
	}
	return otherwise
}

var mediaMagic = []struct {
	typ   string
	magic []byte
}{
	{"image/png", []byte("\x89PNG\r\n\x1a\n")},
	{"image/jpeg", []byte("\xff\xd8\xff")},
	{"application/pdf", []byte("%PDF-")},
}

// mediaType looks only at the content. The declared type and extension prove nothing.
func mediaType(body []byte) string {
	for _, m := range mediaMagic {
		if bytes.HasPrefix(body, m.magic) {
			return m.typ
		}
	}
	if len(body) == 0 || !utf8.Valid(body) {
		return ""
	}
	for i := 0; i < len(body); {
		r, size := utf8.DecodeRune(body[i:])
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' && r != '\f' {
			return ""
		}
		i += size
	}
	return PlainText
}

// fileName reads the raw parameter, because the standard library only strips
// paths written for the server's own system.
func fileName(part *multipart.Part) string {
	_, params, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
	name := strings.ToValidUTF8(params["filename"], "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		// Format characters can reverse how an extension is displayed.
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name))
	// Keep the end, which holds the extension.
	runes := []rune(name)
	name = string(runes[max(0, len(runes)-120):])
	if strings.Trim(name, ". ") == "" {
		return "attachment"
	}
	return name
}

// prepareUpload stores the file before the transaction that records it. The
// cleanup afterwards removes the file unless a row refers to it.
func (s *server) prepareUpload(w http.ResponseWriter, q *request) (handler, error) {
	key, err := q.operationKey()
	if err != nil {
		return nil, err
	}
	u, err := readUpload(w, q.r)
	if err != nil {
		return nil, err
	}
	store, err := files.Open()
	if err != nil {
		return nil, fail(503, "attachments_unavailable")
	}
	// The shared writer hashes this in place of a JSON body.
	if q.body, err = json.Marshal(u); err != nil {
		return nil, err
	}
	// A client that hangs up and retries must not race its own cleanup.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(q.ctx), uploadTimeout)
	q.ctx, q.after = ctx, cancel

	identified, _ := json.Marshal([]string{q.actor.TenantID, q.actor.UserID, key, u.Digest})
	sum := sha256.Sum256(identified)
	storeKey := hex.EncodeToString(sum[:])
	var known bool
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM operation_keys WHERE tenant_id=$1 AND principal_id=$2 AND operation=$3 AND key=$4)`,
			q.actor.TenantID, q.actor.UserID, uploadRoute, key).Scan(&known)
		if err != nil || known {
			return err
		}
		check := *q
		check.tx, check.now = tx, time.Now().UTC()
		if err = check.uploadTarget(u); err != nil {
			return err
		}
		// This waits for a purge of the same key, so it cannot delete the new file.
		_, err = tx.Exec(ctx, `INSERT INTO pending_uploads(tenant_id,store_key) VALUES($1,$2)
 ON CONFLICT (tenant_id,store_key) DO UPDATE SET started_at=clock_timestamp()`, q.actor.TenantID, storeKey)
		return err
	})
	if err != nil {
		return nil, err
	}
	if known {
		// The shared writer replays the receipt. This only runs if it was just purged.
		return func(*request) (result, error) { return result{}, fail(409, "key_conflict") }, nil
	}
	q.after = func() {
		defer cancel()
		s.dropUnreferenced(context.WithoutCancel(ctx), store, q.actor.TenantID, storeKey)
	}
	if store.Put(ctx, storeKey, u.body) != nil {
		return nil, fail(503, "attachments_unavailable")
	}
	return func(q *request) (result, error) { return q.recordUpload(u, storeKey) }, nil
}

func (s *server) dropUnreferenced(ctx context.Context, store files.Store, tenant, key string) {
	ctx, cancel := context.WithTimeout(ctx, uploadTimeout)
	defer cancel()
	var used bool
	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM attachments WHERE tenant_id=$1 AND store_key=$2 AND purged_at IS NULL)`,
		tenant, key).Scan(&used)
	if err == nil && !used {
		err = store.Delete(ctx, key)
	}
	if err == nil {
		// Otherwise the purge tries again.
		_, _ = s.db.Exec(ctx, "DELETE FROM pending_uploads WHERE tenant_id=$1 AND store_key=$2", tenant, key)
	}
}

// uploadTarget locks the owner, so concurrent uploads cannot pass the limit together.
func (q *request) uploadTarget(u upload) error {
	column, owner := "draft_id", u.DraftID
	if u.CaseID != "" {
		column, owner = "case_id", u.CaseID
		f, err := q.load(owner, true)
		if err != nil {
			return err
		}
		if f.Status == "closed" {
			return fail(409, "case_closed")
		}
	} else if err := q.holdDraft(owner); err != nil {
		return err
	}
	attached, err := q.attached(column, owner)
	if err != nil {
		return err
	}
	live := slices.DeleteFunc(attached[owner], func(a Attachment) bool { return a.State == "expired" })
	if len(live) >= maxAttachments {
		return fail(409, "attachment_limit")
	}
	return nil
}

func (q *request) recordUpload(u upload, storeKey string) (result, error) {
	if err := q.uploadTarget(u); err != nil {
		return result{}, err
	}
	digest, err := hex.DecodeString(u.Digest)
	if err != nil {
		return result{}, err
	}
	a := Attachment{Name: u.Name, MediaType: u.MediaType, Bytes: int64(len(u.body)), State: "scanning", Removable: true}
	err = q.tx.QueryRow(q.ctx, `WITH queued AS (INSERT INTO jobs(tenant_id,kind,traceparent) VALUES($1,'scan_attachment',$11) RETURNING id)
 INSERT INTO attachments(tenant_id,draft_id,case_id,creator_id,name,media_type,bytes,digest,store_key,created_at,job_id)
 SELECT $1,nullif($2,''),nullif($3,''),$4,$5,$6,$7,$8,$9,$10,id FROM queued
 ON CONFLICT (tenant_id,store_key) DO NOTHING RETURNING id`,
		q.actor.TenantID, u.DraftID, u.CaseID, q.actor.UserID, a.Name, a.MediaType, a.Bytes, digest, storeKey, q.now, telemetry.Traceparent(q.ctx)).Scan(&a.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		// The receipt has been purged, but its attachment is still on record.
		return result{}, fail(409, "key_conflict")
	}
	if err != nil {
		return result{}, err
	}
	q.r.SetPathValue("id", a.ID) // Names the new attachment in the audit entry.
	return result{status: 201, data: a}, nil
}

// download reads the file after the transaction and answers only once the
// access is on record.
func (s *server) download(q *request) (result, error) {
	a, err := q.attachment(q.r.PathValue("id"), "")
	if err == nil {
		err = a.usable()
	}
	if err != nil {
		return result{}, err
	}
	q.send = func(w http.ResponseWriter) {
		store, err := files.Open()
		if err != nil {
			identity.Problem(w, 503, "attachments_unavailable")
			return
		}
		body, err := store.Get(q.ctx, a.storeKey)
		if err != nil || !Intact(body, a.digest) {
			identity.Problem(w, 503, "attachments_unavailable")
			return
		}
		_, err = s.db.Exec(q.ctx, `INSERT INTO audit_events(tenant_id,principal_id,action,result,resource_id)
 VALUES($1,$2,$3,'success',$4)`, q.actor.TenantID, q.actor.UserID, contentRoute, a.ID)
		if err != nil {
			identity.Problem(w, 503, "unavailable")
			return
		}
		h := w.Header()
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Name}))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write(body)
	}
	return result{}, nil
}

// Intact reports whether stored bytes are still the ones that were uploaded.
func Intact(body, digest []byte) bool {
	sum := sha256.Sum256(body)
	return string(sum[:]) == string(digest)
}

func (q *request) holdDraft(id string) error {
	return q.tx.QueryRow(q.ctx, "SELECT id FROM drafts"+draftOwner+" FOR UPDATE", q.actor.TenantID, q.actor.UserID, id).Scan(&id)
}

// lockDraft checks a new case against the draft it comes from.
func (q *request) lockDraft(in Intake) error {
	if in.DraftID == "" {
		if len(in.AttachmentIDs) > 0 {
			return fail(422, "unknown_attachment")
		}
		return nil
	}
	if err := q.holdDraft(in.DraftID); err != nil {
		return err
	}
	attached, err := q.attached("draft_id", in.DraftID)
	if err != nil {
		return err
	}
	for _, id := range in.AttachmentIDs {
		if !slices.ContainsFunc(attached[in.DraftID], func(a Attachment) bool {
			return a.ID == id && (a.State == "scanning" || a.State == "available")
		}) {
			return fail(422, "unknown_attachment")
		}
	}
	return nil
}

// adoptDraft moves the chosen attachments to the case and drops the rest.
func (q *request) adoptDraft(in Intake, caseID string) error {
	if in.DraftID == "" {
		return nil
	}
	// The scanner may have blocked one since the check, so look again.
	tag, err := q.tx.Exec(q.ctx, `UPDATE attachments SET draft_id=NULL,case_id=$3
 WHERE tenant_id=$1 AND draft_id=$2 AND id=ANY($4) AND state IN ('scanning','available')`,
		q.actor.TenantID, in.DraftID, caseID, in.AttachmentIDs)
	if err != nil {
		return err
	}
	chosen := slices.Compact(slices.Sorted(slices.Values(in.AttachmentIDs)))
	if int(tag.RowsAffected()) != len(chosen) {
		return fail(422, "unknown_attachment")
	}
	return q.dropDraft(in.DraftID)
}

// dropDraft leaves the files to the purge job, which looks for expired rows.
func (q *request) dropDraft(id string) error {
	_, err := q.tx.Exec(q.ctx, `UPDATE attachments SET state='expired',draft_id=NULL WHERE tenant_id=$1 AND draft_id=$2`, q.actor.TenantID, id)
	if err != nil {
		return err
	}
	_, err = q.tx.Exec(q.ctx, "DELETE FROM drafts"+draftOwner, q.actor.TenantID, q.actor.UserID, id)
	return err
}

// deleteAttachment takes it out of reach at once, like dropDraft. The purge job
// then removes the file, its recognized text and the receipts that name it.
func deleteAttachment(q *request) (result, error) {
	a, err := q.attachment(q.r.PathValue("id"), "FOR UPDATE OF a")
	if err != nil {
		return result{}, err
	}
	if !a.Removable {
		return result{}, fail(403, "forbidden")
	}
	var closed bool
	err = q.tx.QueryRow(q.ctx, "SELECT EXISTS(SELECT FROM case_files WHERE tenant_id=$1 AND id=$2 AND status='closed')",
		q.actor.TenantID, a.owner).Scan(&closed)
	if err == nil && closed {
		err = fail(409, "case_closed")
	}
	if err == nil {
		_, err = q.tx.Exec(q.ctx, "UPDATE attachments SET state='expired',draft_id=NULL,case_id=NULL WHERE tenant_id=$1 AND id=$2", q.actor.TenantID, a.ID)
	}
	return result{status: 204}, err
}

func requestRecognition(q *request) (result, error) {
	var in struct {
		Method        string `json:"method"`
		ProviderID    string `json:"providerId"`
		AllowExternal *bool  `json:"allowExternal"`
	}
	if err := q.decode(&in); err != nil {
		return result{}, err
	}
	if in.Method != sites.OCR && in.Method != sites.Multimodal || in.AllowExternal == nil {
		return result{}, fail(400, "invalid_recognition")
	}
	a, err := q.attachment(q.r.PathValue("id"), "FOR SHARE OF a")
	if err == nil {
		err = a.usable()
	}
	if err != nil {
		return result{}, err
	}
	provider := ""
	if a.MediaType != PlainText {
		p, err := q.policy()
		if err != nil {
			return result{}, err
		}
		if !p.Settings.RecognitionEnabled {
			return result{}, fail(409, "recognition_disabled")
		}
		site, err := recognizer(q.actor.TenantID, in.Method, in.ProviderID)
		if err != nil {
			return result{}, err
		}
		if site.External && !*in.AllowExternal {
			return result{}, fail(422, "external_not_allowed")
		}
		provider = site.ID
	}
	t := ticket{State: "pending"}
	err = q.tx.QueryRow(q.ctx, `WITH queued AS (INSERT INTO jobs(tenant_id,kind,traceparent) VALUES($1,'recognition',$9) RETURNING id)
 INSERT INTO recognitions(tenant_id,attachment_id,job_id,actor_id,actor_version,method,provider_id,allow_external,created_at)
 SELECT $1,$2,id,$3,$4,$5,nullif($6,''),$7,$8 FROM queued RETURNING id`,
		q.actor.TenantID, a.ID, q.actor.UserID, q.actor.Version, in.Method, provider, *in.AllowExternal, q.now, telemetry.Traceparent(q.ctx)).Scan(&t.ID)
	return result{status: 202, data: t}, err
}

func recognizer(tenant, method, id string) (sites.Site, error) {
	granted, err := sites.List(sites.Recognition, tenant)
	if err != nil {
		return sites.Site{}, fail(422, "provider_not_authorized")
	}
	granted = slices.DeleteFunc(granted, func(s sites.Site) bool { return s.Kind != method || id != "" && s.ID != id })
	switch {
	case len(granted) == 1:
		return granted[0], nil
	case id != "":
		return sites.Site{}, fail(422, "provider_not_authorized")
	}
	return sites.Site{}, fail(422, "provider_required")
}

// The stored state is already 'unknown' while the only request is under way.
const ticketState = `CASE WHEN state='unknown' AND finished_at IS NULL THEN 'running' ELSE state END`

// listRecognitions returns the latest results, so nobody has to send a file twice.
func listRecognitions(q *request) (result, error) {
	a, err := q.attachment(q.r.PathValue("id"), "")
	if err != nil {
		return result{}, err
	}
	rows, err := q.tx.Query(q.ctx, `SELECT id,`+ticketState+`,coalesce(reason,''),CASE WHEN $3 THEN clues END,method,created_at
 FROM recognitions WHERE tenant_id=$1 AND attachment_id=$2 ORDER BY created_at DESC,id LIMIT 20`, q.actor.TenantID, a.ID, a.State == "available")
	if err != nil {
		return result{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ticket])
	if err != nil {
		return result{}, err
	}
	// Whoever asks has to name one of several services. Endpoints stay private.
	type provider struct {
		ID       string `json:"id"`
		Method   string `json:"method"`
		External bool   `json:"external"`
	}
	providers := []provider{}
	if a.MediaType != PlainText {
		// An invalid configuration approves nothing, as when recognizing.
		granted, _ := sites.List(sites.Recognition, q.actor.TenantID)
		for _, s := range granted {
			providers = append(providers, provider{s.ID, s.Kind, s.External})
		}
	}
	return result{status: 200, data: map[string]any{"items": items, "providers": providers}}, nil
}

func getTicket(q *request) (result, error) {
	id := q.r.PathValue("id")
	if !intakeID.MatchString(id) {
		return result{}, fail(404, "not_found")
	}
	t := ticket{ID: id}
	var attachment string
	err := q.tx.QueryRow(q.ctx, `SELECT attachment_id,`+ticketState+`,
 coalesce(reason,''),clues FROM recognitions WHERE tenant_id=$1 AND id=$2`, q.actor.TenantID, id).
		Scan(&attachment, &t.State, &t.Reason, &t.Clues)
	if err != nil {
		return result{}, err
	}
	a, err := q.attachment(attachment, "")
	if a.State != "available" {
		t.Clues = nil
	}
	return result{status: 200, data: t}, err
}

// AuthorizeRecognition repeats every check of the original request for the
// worker. The caller must not send anything unless ok is true. The locks last
// until tx ends. Plain text has no site.
func AuthorizeRecognition(ctx context.Context, tx pgx.Tx, tenant, id string) (site sites.Site, ok bool, err error) {
	var attachment, actor, method, provider string
	var version int64
	var external bool
	err = tx.QueryRow(ctx, `SELECT attachment_id,actor_id,actor_version,method,coalesce(provider_id,''),allow_external
 FROM recognitions WHERE tenant_id=$1 AND id=$2 AND finished_at IS NULL`, tenant, id).
		Scan(&attachment, &actor, &version, &method, &provider, &external)
	if err != nil {
		return site, false, err
	}
	q := &request{ctx: ctx, tx: tx, now: time.Now().UTC()}
	q.actor, err = identity.Member(ctx, tx, tenant, actor)
	if err == nil && (q.actor.Version != version || !permitted(q.actor, uploadPath, true)) {
		return site, false, nil
	}
	var a Attachment
	if err == nil {
		a, err = q.attachment(attachment, "FOR SHARE OF a")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return site, false, nil
	}
	if err != nil || a.State != "available" {
		return site, false, err
	}
	if a.MediaType == PlainText {
		return site, true, nil
	}
	p, err := q.policy()
	if err != nil || !p.Settings.RecognitionEnabled {
		return site, false, err
	}
	site, err = sites.Find(sites.Recognition, tenant, provider)
	return site, err == nil && site.Kind == method && (external || !site.External), nil
}

// ReadClues turns recognized text into clues for a person to confirm. A
// non-empty reason explains why there are none.
func ReadClues(text string) (c Clues, reason string) {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !strings.ContainsRune("\t\n\r", r) || r == '\ufeff' {
			return -1
		}
		return r
	}, text))
	if text == "" {
		return c, "no_text"
	}
	if utf8.RuneCountInString(text) > maxRecognizedText {
		return c, "text_too_long"
	}
	return parseIntake(text), ""
}
