package investigation

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"charlotte/internal/phrase"
	"charlotte/internal/telemetry"
)

// These references are projected on demand, never written to an investigation report.
type Deployment struct {
	Status    string `json:"status"`
	Commit    string `json:"commit,omitempty"`
	Instance  string `json:"instance,omitempty"`
	Artifact  string `json:"artifact,omitempty"`
	Release   string `json:"release,omitempty"`
	StartedAt string `json:"startedAt,omitempty"`
	EndedAt   string `json:"endedAt,omitempty"`
}

type Location struct {
	Service     string `json:"service"`
	Commit      string `json:"commit"`
	SnapshotRef string `json:"snapshotRef"`
	Digest      string `json:"digest"`
	File        string `json:"file,omitempty"`
	Line        int    `json:"line,omitempty"`
	Symbol      string `json:"symbol,omitempty"`
}

type eventHint struct {
	ID          string    `json:"id"`
	Service     string    `json:"service"`
	Environment string    `json:"environment"`
	At          time.Time `json:"at"`
	Instance    string    `json:"instance,omitempty"`
	Artifact    string    `json:"artifact,omitempty"`
	Code        string    `json:"code,omitempty"`
	Symbol      string    `json:"symbol,omitempty"`
	Operation   string    `json:"operation,omitempty"`
}

type Lookup struct {
	Tenant          string      `json:"tenant"`
	Team            string      `json:"team"`
	System          string      `json:"system"`
	Case            string      `json:"caseId"`
	Run             string      `json:"runId"`
	Actor           string      `json:"actor"`
	Viewer          string      `json:"viewer"`
	Events          []eventHint `json:"events"`
	adapter, config string
	limited         bool
}

func (r Report) Lookup(scope Scope, tenant, id, run, actor, viewer string) *Lookup {
	req := &Lookup{Tenant: tenant, Team: scope.TeamID, System: scope.SystemID, Case: id, Run: run, Actor: actor, Viewer: viewer,
		adapter: os.Getenv("CHARLOTTE_KNOWLEDGE_ADAPTER"), config: os.Getenv("CHARLOTTE_KNOWLEDGE_CONFIG")}
	if req.adapter == "" && req.config == "" {
		return nil
	}
	events := map[Origin]Event{}
	for _, phase := range []map[string]Result{r.Entries, r.Downstream} {
		for _, src := range phase {
			for _, event := range src.Events {
				events[event.Origin] = event
			}
		}
	}
	for _, item := range r.Evidence {
		if item.Kind != "event" || len(item.Origins) == 0 {
			continue
		}
		if len(req.Events) >= 32 {
			req.limited = true
			break
		}
		origin := item.Origins[0]
		event := events[origin]
		req.Events = append(req.Events, eventHint{ID: item.ID, Service: item.Service, Environment: scope.Environments[origin.SourceID], At: item.At,
			Instance: event.Keys["instance"], Artifact: event.Keys["artifact"], Code: event.ErrorCode, Symbol: event.Keys["symbol"], Operation: event.Keys["operation"]})
	}
	return req
}

type reference struct {
	Event      string      `json:"event"`
	Summary    string      `json:"summary"`
	Basis      string      `json:"basis"`
	Deployment *Deployment `json:"deployment"`
	Location   *Location   `json:"location"`
}

// Evidence IDs are derived from reference, so the codes stay outside of it.
type codedReference struct {
	reference
	Codes
}

var slots = make(chan struct{}, 4)
var revisionSHA = regexp.MustCompile(`^[a-f0-9]{40}([a-f0-9]{24})?$`)
var contentSHA = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

func (q *Lookup) Resolve(ctx context.Context) ([]Evidence, phrase.List) {
	ctx, span := telemetry.VersionLookup(ctx)
	outcome := "unavailable"
	defer func() { span.End(outcome) }()
	unavailable := phrase.Of(phrase.New(phrase.VersionUnavailable))
	if !filepath.IsAbs(q.adapter) || !filepath.IsAbs(q.config) {
		return nil, unavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, unavailable
	}
	input, err := json.Marshal(q)
	if err != nil || len(input) > 1<<20 {
		return nil, unavailable
	}
	cmd := exec.CommandContext(ctx, q.adapter, q.config)
	cmd.Stdin = bytes.NewReader(input)
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "LANG", "SSL_CERT_FILE"} {
		if v, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+v)
		}
	}
	cmd.Env = append(cmd.Env, "PYTHONDONTWRITEBYTECODE=1")
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, unavailable
	}
	payload, err := io.ReadAll(io.LimitReader(out, 1<<20))
	out.Close()
	if cmd.Wait() != nil || err != nil || len(payload) >= 1<<20 {
		return nil, unavailable
	}
	var answer struct {
		References []codedReference `json:"references"`
		Gaps       []string         `json:"gaps"`
		GapCodes   []phrase.Phrase  `json:"gapCodes"`
	}
	if json.Unmarshal(payload, &answer) != nil || answer.References == nil {
		return nil, unavailable
	}
	added, ok := q.project(answer.References)
	if !ok {
		return nil, unavailable
	}
	var gaps phrase.List
	for i, text := range answer.Gaps {
		var code phrase.Phrase
		if i < len(answer.GapCodes) {
			code = answer.GapCodes[i].Known(text)
		}
		gaps.Append(text, code)
	}
	if q.limited {
		gaps.Add(phrase.New(phrase.VersionLimited))
	}
	outcome = "complete"
	if len(gaps.Texts) > 0 {
		outcome = "gaps"
	}
	return added, gaps
}

func (r codedReference) known() Codes {
	summary := phrase.Phrase{Code: r.SummaryCode, Params: r.SummaryParams}.Known(r.Summary)
	basis := phrase.Phrase{Code: r.BasisCode, Params: r.BasisParams}.Known(r.Basis)
	return Codes{SummaryCode: summary.Code, SummaryParams: summary.Params, BasisCode: basis.Code, BasisParams: basis.Params}
}

// A location must be backed by one unambiguous deployment for this exact event.
func (q *Lookup) project(refs []codedReference) ([]Evidence, bool) {
	allowed := map[string]eventHint{}
	for _, item := range q.Events {
		allowed[item.ID] = item
	}
	versions := map[string]string{}
	for _, ref := range refs {
		dep := ref.Deployment
		if dep == nil {
			continue
		}
		item := allowed[ref.Event]
		start, err := time.Parse(time.RFC3339Nano, dep.StartedAt)
		if err != nil || item.At.Before(start) || !revisionSHA.MatchString(dep.Commit) ||
			(item.Artifact != "" && item.Artifact != dep.Artifact) || (item.Instance != "" && item.Instance != dep.Instance) {
			return nil, false
		}
		if dep.EndedAt != "" {
			end, err := time.Parse(time.RFC3339Nano, dep.EndedAt)
			if err != nil || !item.At.Before(end) {
				return nil, false
			}
		}
		commit := dep.Commit
		switch dep.Status {
		case "complete":
		case "ambiguous_version", "snapshot_not_ready":
			commit = ""
		default:
			return nil, false
		}
		if existing, ok := versions[ref.Event]; ok && existing != commit {
			return nil, false
		}
		versions[ref.Event] = commit
	}
	var added []Evidence
	for _, ref := range refs {
		item, ok := allowed[ref.Event]
		if !ok || ref.Summary == "" || (ref.Location == nil) == (ref.Deployment == nil) {
			return nil, false
		}
		kind := "deployment"
		if loc := ref.Location; loc != nil {
			if loc.Service != item.Service || loc.Commit == "" || loc.Commit != versions[ref.Event] ||
				loc.SnapshotRef != "dogstack:"+item.Service+":"+loc.Commit || !contentSHA.MatchString(loc.Digest) ||
				!filepath.IsLocal(loc.File) || strings.Contains(loc.File, "\\") || loc.Line < 1 || loc.Symbol == "" {
				return nil, false
			}
			kind = "location"
		}
		added = append(added, Evidence{ID: graphID(kind, ref.reference), Kind: kind, Service: item.Service, At: item.At, RelatedIDs: []string{item.ID},
			Basis: ref.Basis, Summary: ref.Summary, Deployment: ref.Deployment, Location: ref.Location, Codes: ref.known()})
	}
	return added, true
}
