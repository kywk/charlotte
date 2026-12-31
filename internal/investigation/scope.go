package investigation

import (
	"context"
	"maps"
	"slices"

	"charlotte/internal/phrase"

	"github.com/jackc/pgx/v5"
)

type Limits struct {
	Windows      []int `json:"windowsMinutes"`
	MaxCalls     int   `json:"maxCalls"`
	MaxRounds    int   `json:"maxRounds"`
	TotalSeconds int   `json:"totalSeconds"`
}

func Defaults() Limits { return Limits{[]int{5, 15, 30}, 32, 5, 15} }

func (l Limits) Valid() bool {
	if len(l.Windows) == 0 || len(l.Windows) > 8 || l.MaxCalls < 1 || l.MaxCalls > 128 || l.MaxRounds < 1 || l.MaxRounds > 10 || l.TotalSeconds < 1 || l.TotalSeconds > 20 {
		return false
	}
	last := 0
	for _, v := range l.Windows {
		if v <= last || v > 1440 {
			return false
		}
		last = v
	}
	return true
}

// Scope contains no endpoint or credentials. Configuration changes invalidate
// prior selections and partial retries, even if the same ID is reused.
type Scope struct {
	TeamID       string
	SystemID     string
	Versions     map[string]int64
	Environments map[string]string `json:"-"`
	Limits       Limits
}

type Reader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func Sources(ctx context.Context, db Reader, tenant, team, system string) ([]Source, error) {
	rows, err := db.Query(ctx, `SELECT id,version,config FROM log_sources s
  WHERE s.tenant_id=$1 AND config->>'enabled'='true'
  AND EXISTS(SELECT FROM team_systems t WHERE t.tenant_id=$1 AND t.team_id=$2
    AND ($3='' OR t.system_id=$3) AND (s.config->'systemIds') ? t.system_id)
  ORDER BY id`, tenant, team, system)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sources []Source
	for rows.Next() {
		var s Source
		if err := rows.Scan(&s.ID, &s.Version, &s.SourceInput); err != nil {
			return nil, err
		}
		if _, err := Authorize(tenant, s.SourceInput); err == nil {
			sources = append(sources, s)
		}
	}
	return sources, rows.Err()
}

func NewScope(team, system string, sources []Source, limits Limits) Scope {
	scope := Scope{TeamID: team, SystemID: system, Versions: map[string]int64{}, Environments: map[string]string{}, Limits: limits}
	for _, s := range sources {
		scope.Versions[s.ID] = s.Version
		scope.Environments[s.ID] = s.Environment
	}
	return scope
}
func (s Scope) Same(other Scope) bool {
	return s.TeamID == other.TeamID && s.SystemID == other.SystemID && maps.Equal(s.Versions, other.Versions)
}

type Report struct {
	Faults              []FaultGraph `json:",omitempty"`
	Entries, Downstream map[string]Result
	Candidates          []Candidate
	Coverage            []Coverage
	Evidence            []Evidence
	Gaps                []string
	GapCodes            []phrase.Phrase `json:",omitempty"`
	SelectedID          string
	Window              int
	Calls               int
	ElapsedMs           int64
}

// Missed lists the gaps with their codes. Reports from before the codes have none.
func (r Report) Missed() phrase.List { return phrase.List{Texts: r.Gaps, Codes: r.GapCodes} }

func (r *Report) miss(more phrase.List) {
	list := r.Missed().Join(more)
	r.Gaps, r.GapCodes = list.Texts, list.Codes
}

func (r Report) Exhausted(l Limits) bool {
	return r.Calls >= l.MaxCalls || r.ElapsedMs >= int64(l.TotalSeconds*1000)
}

func (r Report) Missing() []string {
	var ids []string
	for _, phase := range r.Coverage {
		for _, s := range phase.Sources {
			if s.Status != "complete" {
				ids = append(ids, s.SourceID)
			}
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}
func (r Report) HasCandidate(id string) bool {
	return slices.ContainsFunc(r.Candidates, func(c Candidate) bool { return c.ID == id })
}
