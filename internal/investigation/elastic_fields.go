package investigation

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
)

type elasticJSON map[string]any

var elasticNames = []string{"timestamp", "traceId", "errorCode", "service", "eventId", "reference", "spanId", "parentSpanId", "requestId", "messageId", "transactionId", "correlationId", "instance", "artifact", "symbol", "operation"}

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
	for _, name := range elasticNames {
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
	return Event{
		At: at.UTC(), Origin: Origin{SourceID: s.ID, Index: row.Index, DocumentID: row.ID, OriginalTime: raw},
		TraceID: values["traceId"], ErrorCode: values["errorCode"], Service: values["service"],
		EventID: values["eventId"], Reference: values["reference"], SpanID: values["spanId"],
		ParentSpanID: values["parentSpanId"], Keys: values,
	}, true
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
