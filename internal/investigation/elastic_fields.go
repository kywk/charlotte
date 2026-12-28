package investigation

import (
	"encoding/json"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type elasticJSON map[string]any

var elasticNames = []string{"timestamp", "traceId", "errorCode", "service", "eventId", "reference", "spanId", "parentSpanId", "requestId", "messageId", "transactionId", "correlationId", "instance", "artifact", "symbol", "operation", "failureKind", "impact", "causeSpanId", "attempt", "statusCode", "messageRole"}

type elasticCondition struct {
	name   string
	values []string
	prefix bool
}

// Build the ES filters and the local check from the same logical conditions.
func elasticQuery(s Source, q Query) (elasticJSON, func(Event) bool) {
	stamp := s.Fields["timestamp"]
	if stamp == "" || q.From.IsZero() || q.To.IsZero() || q.To.Before(q.From) || (s.Fields["traceId"] == "" && s.Fields["errorCode"] == "") {
		return nil, nil
	}
	filters := []elasticJSON{{"range": elasticJSON{stamp: elasticJSON{"gte": q.From.UTC(), "lte": q.To.UTC()}}}}
	var conditions []elasticCondition
	anyMatch := q.Match != nil
	if anyMatch {
		// Match is scoped by the caller to identifiers approved for this hop.
		for _, name := range elasticNames[1:] {
			if name == "errorCode" || name == "service" || s.Fields[name] == "" {
				continue
			}
			var values []string
			for _, v := range q.Match[name] {
				if v != "" {
					values = append(values, v)
				}
			}
			if len(values) > 0 {
				conditions = append(conditions, elasticCondition{name, values, false})
			}
		}
	} else {
		c := q.Clues
		if c.TraceID == "" && c.TracePrefix == "" && c.ErrorCode == "" {
			return nil, nil
		}
		for _, item := range []struct {
			name, value string
			prefix      bool
		}{
			{"traceId", c.TraceID, false}, {"traceId", c.TracePrefix, true}, {"errorCode", c.ErrorCode, false}, {"reference", c.Reference, false}, {"service", c.Service, false},
		} {
			if item.value == "" {
				continue
			}
			if s.Fields[item.name] == "" {
				return nil, nil
			}
			conditions = append(conditions, elasticCondition{item.name, []string{item.value}, item.prefix})
		}
	}
	if len(conditions) == 0 {
		return nil, nil
	}
	var clauses []elasticJSON
	for _, c := range conditions {
		op := "term"
		var value any = c.values[0]
		if c.prefix {
			op = "prefix"
		} else if len(c.values) > 1 {
			op = "terms"
			value = c.values
		}
		clauses = append(clauses, elasticJSON{op: elasticJSON{s.Fields[c.name]: value}})
	}
	if anyMatch {
		filters = append(filters, elasticJSON{"bool": elasticJSON{"should": clauses, "minimum_should_match": 1}})
	} else {
		filters = append(filters, clauses...)
	}
	restrictService := len(s.Services) > 0 && s.Fields["service"] != ""
	if restrictService {
		filters = append(filters, elasticJSON{"terms": elasticJSON{s.Fields["service"]: s.Services}})
	}
	var fields []string
	for _, name := range slices.Concat(elasticNames, []string{"outcome", "message"}) {
		if path := s.Fields[name]; path != "" {
			fields = append(fields, path)
		}
	}
	body := elasticJSON{
		"size": s.MaxHits, "track_total_hits": true, "_source": fields,
		"query": elasticJSON{"bool": elasticJSON{"filter": filters}},
		"sort":  []elasticJSON{{stamp: "asc"}},
	}
	return body, func(e Event) bool {
		if restrictService && !slices.Contains(s.Services, e.Service) {
			return false
		}
		for _, c := range conditions {
			value := e.Keys[c.name]
			matched := slices.Contains(c.values, value)
			if c.prefix {
				matched = strings.HasPrefix(value, c.values[0])
			}
			if matched == anyMatch {
				return anyMatch
			}
		}
		return !anyMatch
	}
}

func elasticEvent(s Source, row elasticHit, loc *time.Location) (Event, bool) {
	values := make(map[string]string)
	for _, name := range elasticNames {
		if path := s.Fields[name]; path != "" {
			if v := elasticValue(row.Source, path); v != "" {
				values[name] = v
			}
		}
	}
	raw := values["timestamp"]
	at, ok := elasticTime(raw, loc)
	if !ok || row.Index == "" || row.ID == "" {
		return Event{}, false
	}
	delete(values, "timestamp")
	event := Event{
		At: at.UTC(), Origin: Origin{SourceID: s.ID, Index: row.Index, DocumentID: row.ID, OriginalTime: raw},
		TraceID: values["traceId"], ErrorCode: values["errorCode"], Service: values["service"],
		EventID: values["eventId"], Reference: values["reference"], SpanID: values["spanId"],
		ParentSpanID: values["parentSpanId"], Keys: values,
	}
	event.Outcome = "unknown"
	if path := s.Fields["outcome"]; path != "" {
		event.Outcome = normalizeOutcome(elasticValue(row.Source, path))
	} else if event.ErrorCode != "" {
		event.Outcome = "error"
	}
	if path := s.Fields["message"]; path != "" {
		msg := []rune(maskEventText(strings.TrimSpace(elasticValue(row.Source, path)), event.Identifiers()))
		event.Message = string(msg[:min(300, len(msg))])
	}
	return event, true
}

func elasticValue(source map[string]any, path string) string {
	for {
		if v, ok := source[path]; ok {
			switch v := v.(type) {
			case string:
				return v
			case json.Number:
				return v.String()
			default:
				return ""
			}
		}
		key, rest, ok := strings.Cut(path, ".")
		if !ok {
			return ""
		}
		source, ok = source[key].(map[string]any)
		if !ok {
			return ""
		}
		path = rest
	}
}

func elasticTime(raw string, loc *time.Location) (time.Time, bool) {
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
		switch len(raw) {
		case 10:
			return time.Unix(n, 0), true
		case 13:
			return time.UnixMilli(n), true
		}
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05Z0700", "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if at, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}

func normalizeOutcome(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "ok", "success", "successful", "succeeded", "pass", "passed", "complete", "completed", "true", "成功":
		return "ok"
	case "error", "failed", "failure", "fail", "exception", "fatal", "false", "失敗", "錯誤":
		return "error"
	case "timeout", "timedout", "timed out", "time_out", "time-out", "deadline exceeded", "逾時", "超時":
		return "timeout"
	}
	code, _ := strconv.Atoi(value)
	switch {
	case code == 408 || code == 504:
		return "timeout"
	case code >= 200 && code < 400:
		return "ok"
	case code >= 400 && code < 600:
		return "error"
	}
	return "unknown"
}

func (e Event) Identifiers() []string {
	ids := []string{e.TraceID, e.EventID, e.Reference, e.SpanID, e.ParentSpanID, e.Origin.DocumentID}
	for k, v := range e.Keys {
		switch k {
		case "errorCode", "service", "operation", "symbol":
		default:
			ids = append(ids, v)
		}
	}
	return ids
}

var possibleIPv6 = regexp.MustCompile(`(?i)[a-f0-9:]*:[a-f0-9:]*:[a-f0-9:.]*`)

var sensitiveText = regexp.MustCompile(`(?i)` + strings.Join([]string{
	`["']?[\w.-]*(?:password|passwd|passphrase|pwd|secret|token|api[_-]?key|authorization|credential|密碼|權杖)["']?\s*[:=]\s*(?:bearer\s+)?(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[^\s,;，。}]+)`,
	`bearer\s+[^\s,;，。}"']+`,
	`(?:[a-z][a-z0-9+.-]*://|www\.)[^\s<>"'，。]+`,
	`[\w.%+-]+@[\w.-]+\.[a-z]{2,}`,
	`eyJ[\w-]*\.[\w-]+\.[\w-]*`,
	`[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}|[a-f0-9]{16,}`,
	`(?:\d{1,3}\.){3}\d{1,3}`,
	`[a-z][1289]\d{8}`,
	`(?:\+?\d{1,3}[- .]?)?\(?\d{2,4}\)?[- .]?\d{3,4}[- .]?\d{3,4}(?:[- ]?\d{3,4})*\d*|\d{8,}`,
}, "|"))

// NewMasker compiles the known identifiers once for the entire round.
func NewMasker(known []string) func(string) string {
	var terms []string
	for _, id := range known {
		id = strings.TrimSpace(id)
		if utf8.RuneCountInString(id) >= 4 {
			terms = append(terms, regexp.QuoteMeta(id))
		}
	}
	var ids *regexp.Regexp
	if len(terms) > 0 {
		slices.Sort(terms)
		var err error
		ids, err = regexp.Compile("(?i)" + strings.Join(slices.Compact(terms), "|"))
		if err != nil {
			return func(string) string { return "[遮罩]" }
		}
		ids.Longest()
	}
	return func(text string) string {
		var extra [][]int
		if ids != nil {
			extra = ids.FindAllStringIndex(text, -1)
		}
		return maskSpans(text, extra)
	}
}

// maskEventText avoids compiling a fresh regexp per log hit while applying the
// same sensitive patterns and case-insensitive known-identifier masking.
func maskEventText(text string, known []string) string {
	if text == "" {
		return ""
	}
	var extra [][]int
	if len(known) > 0 {
		lower := strings.ToLower(text)
		// Byte-index alignment holds when ToLower preserves byte length (true for ASCII logs).
		if len(lower) == len(text) {
			for _, id := range known {
				id = strings.TrimSpace(id)
				if utf8.RuneCountInString(id) < 4 {
					continue
				}
				needle := strings.ToLower(id)
				if len(needle) != len(id) {
					return NewMasker(known)(text)
				}
				for offset := 0; offset < len(lower); {
					idx := strings.Index(lower[offset:], needle)
					if idx < 0 {
						break
					}
					start := offset + idx
					extra = append(extra, []int{start, start + len(needle)})
					offset = start + len(needle)
				}
			}
		} else {
			return NewMasker(known)(text)
		}
	}
	return maskSpans(text, extra)
}

func maskSpans(text string, extra [][]int) string {
	// Match the original text so a numeric mask cannot split a known ID.
	spans := sensitiveText.FindAllStringIndex(text, -1)
	if len(extra) > 0 {
		spans = append(spans, extra...)
	}
	for _, span := range possibleIPv6.FindAllStringIndex(text, -1) {
		if ip, err := netip.ParseAddr(text[span[0]:span[1]]); err == nil && ip.Is6() {
			spans = append(spans, span)
		}
	}
	if len(spans) == 0 {
		return text
	}
	slices.SortFunc(spans, func(a, b []int) int { return a[0] - b[0] })
	var out strings.Builder
	out.Grow(len(text))
	end := 0
	for _, span := range spans {
		if span[0] >= end {
			out.WriteString(text[end:span[0]])
			out.WriteString("[遮罩]")
		}
		end = max(end, span[1])
	}
	out.WriteString(text[end:])
	return out.String()
}
