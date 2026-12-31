package analysis

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"charlotte/internal/investigation"
)

func DigestOf(e investigation.Evidence) string {
	e.At = e.At.UTC()
	// The sentences count, not how an interface translates them.
	e.Codes = investigation.Codes{}
	data, err := json.Marshal(e)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (m Manifest) cite(alias string, e investigation.Evidence) {
	m.Evidence[alias] = Citation{EvidenceID: e.ID, Kind: e.Kind, Outcome: e.Outcome, Digest: DigestOf(e)}
}

func entryTime(r investigation.Report, events []investigation.Evidence) time.Time {
	entries := map[investigation.Origin]bool{}
	for _, result := range r.Entries {
		for _, e := range result.Events {
			entries[e.Origin] = true
		}
	}
	for _, e := range events {
		for _, o := range e.Origins {
			if entries[o] {
				return e.At
			}
		}
	}
	for _, c := range r.Candidates {
		if c.ID == r.SelectedID {
			return c.At
		}
	}
	if len(events) > 0 {
		return events[0].At
	}
	return time.Time{}
}

// BuildPacket also masks known, the identifiers a caller typed into the case.
func BuildPacket(symptoms string, known []string, report investigation.Report, knowledge []investigation.Evidence, gaps []string, allowed []string) (Packet, Manifest) {
	p := Packet{Events: []PacketEvent{}, Locations: []PacketLocation{}, Gaps: []string{}, AllowedLookups: []string{}}
	m := Manifest{Evidence: map[string]Citation{}, Services: map[string]string{}, Partial: len(report.Coverage) == 0}
	for _, c := range report.Coverage {
		if c.Coverage != "complete" {
			m.Partial = true
		}
	}
	for _, kind := range allowed {
		switch kind {
		case "trace", "correlation", "request", "transaction", "message", "service", "symbol", "call":
			p.AllowedLookups = append(p.AllowedLookups, kind)
		}
	}
	// Before selection the report contains events from every candidate.
	var events []investigation.Evidence
	if report.SelectedID != "" {
		for _, e := range report.Evidence {
			if e.Kind == "event" && e.ID != "" {
				events = append(events, e)
			}
		}
	}
	byTime := func(a, b investigation.Evidence) int { return a.At.Compare(b.At) }
	slices.SortStableFunc(events, byTime)
	zero := entryTime(report, events)
	services := map[string]string{}
	for _, e := range events {
		if _, ok := services[e.Service]; !ok {
			alias := serviceAlias(len(services) + 1)
			services[e.Service] = alias
			m.Services[alias] = e.Service
		}
	}
	mask := packetMask(report, services, known)
	p.Symptoms = mask(symptoms)
	for _, gap := range slices.Concat(report.Gaps, gaps) {
		p.Gaps = append(p.Gaps, mask(gap))
	}
	eventIDs := map[string]PacketEvent{}
	for _, e := range events {
		if len(p.Events) == 64 {
			p.Gaps = append(p.Gaps, "事件超過上限，僅提供前 64 筆。")
			break
		}
		id := "E" + strconv.Itoa(len(p.Events)+1)

		outcome := e.Outcome
		switch outcome {
		case "ok", "error", "timeout":
		default:
			outcome = "unknown"
		}
		item := PacketEvent{ID: id, ServiceAlias: services[e.Service], OffsetMs: e.At.Sub(zero).Milliseconds(), Outcome: outcome, Summary: mask(e.Summary)}
		eventIDs[e.ID] = item
		p.Events = append(p.Events, item)
		m.cite(id, e)
	}
	versions := map[[2]string]string{}
	locations := slices.Clone(knowledge)
	slices.SortStableFunc(locations, byTime)
	for _, e := range locations {
		loc := e.Location
		if strings.HasPrefix(e.Basis, "檢索候選") || e.Kind != "location" || e.ID == "" || loc == nil || loc.Commit == "" || loc.Digest == "" || len(e.RelatedIDs) != 1 {
			continue
		}
		event := eventIDs[e.RelatedIDs[0]]
		if event.ID == "" || loc.Service != m.Services[event.ServiceAlias] {
			continue
		}
		if len(p.Locations) == 32 {
			p.Gaps = append(p.Gaps, "程式位置超過上限，僅提供前 32 筆。")
			break
		}
		key := [2]string{loc.Service, loc.Commit}
		if versions[key] == "" {
			versions[key] = "V" + strconv.Itoa(len(versions)+1)
		}
		id := "L" + strconv.Itoa(len(p.Locations)+1)
		// Only forward recognized categories, never adapter prose or paths.
		summary := "同版程式位置，待確認是否執行。"
		switch e.Basis {
		case "堆疊符號", "implements", "raises · 同版 CodeGraph", "例外轉換", "靜態訊息線索", "靜態傳遞線索":
			summary = e.Basis + "，待確認是否執行。"
		}
		p.Locations = append(p.Locations, PacketLocation{ID: id, EventID: event.ID, VersionAlias: versions[key], Summary: mask(summary)})
		m.cite(id, e)
	}
	return p, m
}
