package analysis

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

var errResponse = errors.New("analysis: invalid agent response")

const (
	maxResponseBytes = 256 << 10
	maxResponseItems = 256
	maxResponseChars = 8192
)

func unfence(raw []byte) []byte {
	raw = bytes.Trim(raw, " \r\n\t")
	if !bytes.HasPrefix(raw, []byte("```")) {
		return raw
	}
	start, rest, ok := bytes.Cut(raw, []byte("\n"))
	label := strings.TrimSpace(string(start[3:]))
	end := bytes.LastIndexByte(rest, '\n')
	if !ok || label != "" && !strings.EqualFold(label, "json") || end < 0 || string(bytes.TrimSpace(rest[end+1:])) != "```" {
		return raw
	}
	return rest[:end]
}

// ParseResponse validates the wire format. The caller checks citations against the round's manifest.
func ParseResponse(raw json.RawMessage) (Response, error) {
	if len(raw) > maxResponseBytes || !utf8.Valid(raw) {
		return Response{}, errResponse
	}
	raw = unfence(raw)
	if !json.Valid(raw) {
		return Response{}, errResponse
	}
	if !validValue(json.NewDecoder(bytes.NewReader(raw)), 0) {
		return Response{}, errResponse
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var wire struct {
		Analysis
		Lookups []Lookup `json:"lookups"`
	}
	if d.Decode(&wire) != nil {
		return Response{}, errResponse
	}
	if wire.Lookups != nil {
		if len(wire.Lookups) == 0 {
			return Response{}, errResponse
		}
		for _, l := range wire.Lookups {
			switch l.Kind {
			case "trace", "correlation", "request", "transaction", "message", "service", "symbol", "call":
			default:
				return Response{}, errResponse
			}
			if !refPattern.MatchString(l.EvidenceID) || l.Question == "" {
				return Response{}, errResponse
			}
		}
		return Response{Lookups: wire.Lookups}, nil
	}
	a := &wire.Analysis
	if a.Summary == "" || a.SuggestedReply == "" || a.Facts == nil || a.Hypotheses == nil || a.Gaps == nil || a.NextSteps == nil {
		return Response{}, errResponse
	}
	if a.Impact != nil && !validFact(*a.Impact) {
		return Response{}, errResponse
	}
	for _, f := range a.Facts {
		if !validFact(f) {
			return Response{}, errResponse
		}
	}
	for _, h := range a.Hypotheses {
		switch h.Confidence {
		case "高", "中", "低", "證據不足":
		default:
			return Response{}, errResponse
		}
		if h.Cause == "" || h.SuspectedSystem == "" || h.Basis == "" || len(h.Support) == 0 || h.Against == nil || !validRefs(h.Support) || !validRefs(h.Against) {
			return Response{}, errResponse
		}
	}
	return Response{Analysis: a}, nil
}

func validFact(f Fact) bool {
	return f.Statement != "" && len(f.EvidenceIDs) > 0 && validRefs(f.EvidenceIDs)
}

func validRefs(ids []string) bool {
	for _, id := range ids {
		if !refPattern.MatchString(id) {
			return false
		}
	}
	return true
}

// Struct decoding alone accepts duplicate and case-folded keys and turns null into zero values.
func validValue(d *json.Decoder, depth int) bool {
	if depth > 4 {
		return false
	}
	token, err := d.Token()
	if err != nil {
		return false
	}
	if s, ok := token.(string); ok {
		return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= maxResponseChars
	}
	switch token {
	case json.Delim('{'):
		seen := make(map[string]bool)
		for d.More() {
			key, _ := d.Token()
			name, _ := key.(string)
			switch name {
			case "summary", "facts", "hypotheses", "impact", "gaps", "nextSteps", "questions", "suggestedReply",
				"statement", "evidenceIds", "cause", "suspectedSystem", "confidence", "basis", "support", "against", "counterpoint",
				"lookups", "kind", "evidenceId", "question":
			default:
				return false
			}
			if seen[name] || !validValue(d, depth+1) {
				return false
			}
			seen[name] = true
		}
		if depth == 0 && seen["lookups"] && len(seen) != 1 {
			return false
		}
	case json.Delim('['):
		for i := 0; d.More(); i++ {
			if i >= maxResponseItems || !validValue(d, depth+1) {
				return false
			}
		}
	default:
		return false
	}
	_, err = d.Token()
	return err == nil
}
