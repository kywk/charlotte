package mcp

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"charlotte/internal/cases"
	"charlotte/internal/identity"
)

const (
	idPattern = `^[A-Za-z0-9._-]{1,128}$`
	maxQuery  = 200
)

var validID = regexp.MustCompile(idPattern)

type tool struct {
	name, title, description string
	grant                    string
	args                     []string
	// Fields of the REST answer that the tool passes on.
	fields []string
}

// Every tool also needs cases:read, which the REST read enforces by itself.
var tools = []tool{
	{"case_summary", "案件摘要", "讀取案件現況、處理歷程、關聯異常與下一步。", "cases:read",
		[]string{"caseId"}, []string{"record", "events", "incidentIds", "nextStep"}},
	{"case_candidates", "調查候選", "讀取指定調查修訂的候選操作與查詢完整度。", "cases:read",
		[]string{"caseId", "runId"}, []string{"run", "candidates", "selectedId", "coverage", "nextStep"}},
	{"case_timeline", "事件時間線", "依時間讀取指定調查修訂的證據、來源完整度與缺口。不含 AI 研判。", "evidence:read",
		[]string{"caseId", "runId"}, []string{"run", "selectedId", "coverage", "evidence", "gaps", "nextStep"}},
	{"source_evidence", "單筆證據", "以時間線列出的 evidenceId 讀取一筆事件、關聯、部署或程式位置。", "evidence:read",
		[]string{"caseId", "runId", "evidenceId"}, []string{"run"}},
	{"search_cases_knowledge", "歷史案例", "以症狀或錯誤碼查詢已核准且可讀的歷史案例。結果只供查證方向，不是本案證據，也不代表本案原因相同。", "cases:read",
		[]string{"query"}, []string{"title", "symptoms", "confirmedCause", "solution"}},
}

func known(name string) bool {
	return slices.ContainsFunc(tools, func(t tool) bool { return t.name == name })
}

func (t tool) missing(a identity.Actor) string {
	for _, grant := range []string{"cases:read", t.grant} {
		if !slices.Contains(a.Permissions, grant) {
			return grant
		}
	}
	return ""
}

func available(a identity.Actor) []any {
	list := []any{}
	for _, t := range tools {
		if t.missing(a) != "" {
			continue
		}
		properties := map[string]any{}
		for _, arg := range t.args {
			properties[arg] = map[string]any{"type": "string", "pattern": idPattern}
			if arg == "query" {
				properties[arg] = map[string]any{"type": "string", "minLength": 1, "maxLength": maxQuery, "pattern": `\S`}
			}
		}
		list = append(list, map[string]any{"name": t.name, "title": t.title, "description": t.description,
			"inputSchema": map[string]any{"type": "object", "properties": properties, "required": t.args, "additionalProperties": false},
			"annotations": map[string]any{"readOnlyHint": true, "openWorldHint": false}})
	}
	return list
}

func (t tool) arguments(raw json.RawMessage) (map[string]string, bool) {
	fields, ok := object(raw)
	if !ok || len(fields) != len(t.args) {
		return nil, false
	}
	args := map[string]string{}
	for _, arg := range t.args {
		v := text(fields[arg])
		if arg == "query" {
			ok = strings.TrimSpace(v) != "" && utf8.RuneCountInString(v) <= maxQuery
		} else {
			ok = validID.MatchString(v)
		}
		if !ok {
			return nil, false
		}
		args[arg] = v
	}
	return args, true
}

// Codes shared by the audit result and the tool error.
var toolErrors = map[string]string{
	"invalid_arguments": "參數不符合工具的輸入格式。",
	"not_found":         "找不到資料，或目前無權讀取。",
	"unavailable":       "暫時無法讀取，請稍後再試。",
}

func (s *server) call(w http.ResponseWriter, r *http.Request, a identity.Actor, m message) {
	i := slices.IndexFunc(tools, func(t tool) bool { return t.name == m.name })
	if i < 0 {
		if s.record(w, r, a, m.name, "unknown_tool", "") {
			reject(w, 200, m.id, rpcError{Code: -32602, Message: "Unknown tool"})
		}
		return
	}
	t := tools[i]
	if grant := t.missing(a); grant != "" {
		if s.record(w, r, a, t.name, "denied", "") {
			insufficient(w, "mcp:read "+grant)
		}
		return
	}
	data, resource, status := s.run(r, t, m.params["arguments"])
	result := map[int]string{200: "success", 400: "invalid_arguments", 401: "denied", 403: "denied", 404: "not_found"}[status]
	if result == "" {
		result = "unavailable"
	}
	// An identifier that did not resolve is only caller input, so it is not kept.
	if !s.record(w, r, a, t.name, result, resource) {
		return
	}
	switch status {
	case 401:
		// Revoked while the call was running.
		unauthenticated(w)
		return
	case 403:
		insufficient(w, "mcp:read "+t.grant)
		return
	}
	if result != "success" {
		data = map[string]any{"code": result, "message": toolErrors[result]}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		identity.Problem(w, 503, "unavailable")
		return
	}
	reply(w, m.id, map[string]any{"resultType": "complete", "isError": result != "success", "structuredContent": json.RawMessage(raw),
		"content": []any{map[string]string{"type": "text", "text": string(raw)}}})
}

func (s *server) run(r *http.Request, t tool, raw json.RawMessage) (data map[string]any, resource string, status int) {
	args, ok := t.arguments(raw)
	if !ok {
		return nil, "", 400
	}
	if t.name == "search_cases_knowledge" {
		return s.history(r, t, args["query"])
	}
	path, resource := "/api/v1/cases/"+args["caseId"], args["caseId"]
	if run := args["runId"]; run != "" {
		path += "/investigations/" + run
		resource += "/" + run
	}
	if t.grant != "evidence:read" {
		r = r.WithContext(cases.StoredOnly(r.Context()))
	}
	view, status := s.get(r, path)
	if status != 200 {
		return nil, "", status
	}
	data = map[string]any{}
	for _, field := range t.fields {
		if v := view[field]; v != nil {
			data[field] = v
		}
	}
	if t.grant != "evidence:read" {
		return data, resource, 200
	}
	evidence := []json.RawMessage{}
	if v := view["evidence"]; v != nil && json.Unmarshal(v, &evidence) != nil {
		return nil, "", 503
	}
	if id := args["evidenceId"]; id != "" {
		i := slices.IndexFunc(evidence, func(item json.RawMessage) bool {
			fields, _ := object(item)
			return text(fields["id"]) == id
		})
		if i < 0 {
			return nil, "", 404
		}
		data["evidence"] = evidence[i]
		return data, resource + "/" + id, 200
	}
	// Version evidence arrives after the events it belongs to.
	slices.SortStableFunc(evidence, func(a, b json.RawMessage) int { return occurred(a).Compare(occurred(b)) })
	data["evidence"] = evidence
	return data, resource, 200
}

// history passes on reviewed cases only. An empty answer is never filled in
// with this case or a model's guess.
func (s *server) history(r *http.Request, t tool, query string) (map[string]any, string, int) {
	view, status := s.get(r, "/api/v1/knowledge?"+url.Values{"status": {"approved"}, "limit": {"10"}, "q": {query}}.Encode())
	if status != 200 {
		return nil, "", status
	}
	var found []map[string]json.RawMessage
	if json.Unmarshal(view["items"], &found) != nil {
		return nil, "", 503
	}
	items := []any{}
	for _, item := range found {
		shared := map[string]json.RawMessage{}
		for _, field := range t.fields {
			shared[field] = item[field]
		}
		items = append(items, shared)
	}
	notice := "歷史案例只供查證方向，不代表本案原因相同。"
	if len(items) == 0 {
		notice = "查無可讀且已核准的相似歷史案例。請依本案證據查證。"
	}
	return map[string]any{"items": items, "notice": notice}, "", 200
}

func occurred(item json.RawMessage) time.Time {
	fields, _ := object(item)
	at, _ := time.Parse(time.RFC3339Nano, text(fields["at"]))
	return at
}
