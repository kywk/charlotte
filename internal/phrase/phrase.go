// Package phrase holds every sentence that the service itself writes for a
// reader, together with its code. An interface in another language translates by
// code. What people, agents and logs wrote has no code.
package phrase

import "strings"

// Code never changes once released.
type Code string

const (
	CaseWaitingClues       Code = "next_waiting_clues"
	CaseSearching          Code = "next_searching"
	CaseAwaitingCandidate  Code = "next_awaiting_candidate"
	CaseVerifying          Code = "next_verifying"
	CaseAnalyzing          Code = "next_analyzing"
	CaseInsufficient       Code = "next_insufficient"
	CaseFailed             Code = "next_failed"
	CaseCompleted          Code = "next_completed"
	CasePendingReply       Code = "next_pending_reply"
	CaseResolved           Code = "next_resolved"
	CaseClosed             Code = "next_closed"
	RunEvidenceExpired     Code = "next_evidence_expired"
	RunScopeChanged        Code = "next_scope_changed"
	RunNoLogs              Code = "next_no_logs"
	RunCheckGaps           Code = "next_check_gaps"
	RunNoEntry             Code = "next_no_entry"
	AnalysisWaiting        Code = "next_analysis_waiting"
	AnalysisUnknown        Code = "next_analysis_unknown"
	AnalysisFailed         Code = "next_analysis_failed"
	AnalysisCancelled      Code = "next_analysis_cancelled"
	AnalysisExpired        Code = "next_analysis_expired"
	AssessInsufficient     Code = "assessment_insufficient"
	AssessInsufficientStep Code = "assessment_insufficient_step"
	AssessConfirmed        Code = "assessment_confirmed"
	AssessConfirmedStep    Code = "assessment_confirmed_step"
	AssessConfirmedReply   Code = "assessment_confirmed_reply"
	AssessAI               Code = "assessment_ai"
	AssessAIWithdrawn      Code = "assessment_ai_withdrawn"
	WithdrawnSummary       Code = "withdrawn_summary"
	WithdrawnReply         Code = "withdrawn_reply"
	WithdrawnGap           Code = "withdrawn_gap"
	WithdrawnStep          Code = "withdrawn_step"

	GapEntryIncomplete      Code = "gap_entry_incomplete"
	GapNoDownstream         Code = "gap_no_downstream"
	GapDownstreamIncomplete Code = "gap_downstream_incomplete"
	GapEventConflict        Code = "gap_event_conflict"
	GapOutcomeConflict      Code = "gap_outcome_conflict"
	GapCallLimit            Code = "gap_call_limit"
	GapLinkLimit            Code = "gap_link_limit"
	GapCallLoop             Code = "gap_call_loop"
	GapManyCallers          Code = "gap_many_callers"
	GapSpreadLoop           Code = "gap_spread_loop"
	GapNoFailure            Code = "gap_no_failure"
	GapCheckParameters      Code = "gap_check_parameters"
	GapTimeoutSide          Code = "gap_timeout_side"
	GapCheckChain           Code = "gap_check_chain"
	GapNoCalls              Code = "gap_no_calls"
	GapSupport              Code = "gap_support"

	BasisTrace     Code = "basis_trace"
	BasisPrefix    Code = "basis_trace_prefix"
	BasisErrorCode Code = "basis_error_code"
	BasisReference Code = "basis_reference"
	BasisService   Code = "basis_service"
	BasisTime      Code = "basis_time"
	BasisEntry     Code = "basis_entry"
	EvidenceEvent  Code = "evidence_event"
	EvidenceLink   Code = "evidence_link"

	VersionUnavailable Code = "version_unavailable"
	VersionLimited     Code = "version_limited"

	ProbeOK     Code = "probe_ok"
	ProbeFailed Code = "probe_failed"

	RoleManual     Code = "role_manual"
	RoleDuty       Code = "role_duty"
	RoleSubstitute Code = "role_substitute"

	NoticeIncidentFixed     Code = "notice_incident_fixed"
	NoticeAssigned          Code = "notice_case_assigned"
	NoticeFirstSoon         Code = "notice_first_soon"
	NoticeFirstOverdue      Code = "notice_first_overdue"
	NoticeResolutionSoon    Code = "notice_resolution_soon"
	NoticeResolutionOverdue Code = "notice_resolution_overdue"

	ReasonRepairCheck Code = "reason_repair_check"
	ReasonFeedback    Code = "reason_analysis_feedback"
	ReplyPhone        Code = "reply_phone"
	ReplyEmail        Code = "reply_email"
	ReplyExternal     Code = "reply_external"
	ReplyInPerson     Code = "reply_in_person"
	CaseUndescribed   Code = "case_undescribed"
	FilePurged        Code = "file_purged"
)

// UnknownService is written where a version sentence has no service to name.
// Its parameter stays empty, so a reader can use their own word.
const UnknownService = "未知服務"

var texts = map[Code]string{
	CaseWaitingClues:       "請補充完整追蹤碼，或提供畫面追蹤碼、錯誤碼其中之一及事發時間。",
	CaseSearching:          "正在查詢獲准的日誌來源。",
	CaseAwaitingCandidate:  "請核對操作時間、參照編號與候選依據，確認後再追查下游。",
	CaseVerifying:          "正在核對事發版本與程式位置，可先查看事件時間線。",
	CaseAnalyzing:          "正在分析已取得的證據，可先查看事件時間線。",
	CaseInsufficient:       "未找到可確認的操作，請補充時間或其他線索。",
	CaseFailed:             "調查已失效，請確認案件權限及來源設定後重查。",
	CaseCompleted:          "請開啟調查核對可用證據，再決定如何回覆。",
	CasePendingReply:       "請確認處理結果，聯絡報案人並記錄實際回覆。",
	CaseResolved:           "確認本輪已聯絡後，填寫結案理由。",
	CaseClosed:             "案件已結案。問題再次發生時可附理由重開。",
	RunEvidenceExpired:     "調查證據已過保存期限，僅保留案件處理歷程。",
	RunScopeChanged:        "來源範圍已變更，請重新調查。",
	RunNoLogs:              "舊版調查沒有可核對的日誌，請重新調查。",
	RunCheckGaps:           "部分日誌或關聯尚待查證，請確認候選與缺口。",
	RunNoEntry:             "沒有可查詢的入口，請確認系統與來源設定。",
	AnalysisWaiting:        "正在等待 AI 回應，尚未取得分析結果。",
	AnalysisUnknown:        "無法確認分析服務是否已受理，系統不會自動重送。可先依現有時間線處理。",
	AnalysisFailed:         "分析未能完成，可沿用現有時間線與缺口交接。",
	AnalysisCancelled:      "分析已取消，現有時間線不受影響。如仍需分析，請補充線索重新調查。",
	AnalysisExpired:        "分析內容已過保存期限，現有時間線不受影響。",
	AssessInsufficient:     "目前資料不足以判定異常原因。",
	AssessInsufficientStep: "補充線索或請工程人員查證缺漏來源。",
	AssessConfirmed:        "已確認符合線索的操作，仍需核對實際影響。",
	AssessConfirmedStep:    "向報案人確認操作結果與影響範圍。",
	AssessConfirmedReply:   "我們已受理您的回報，正在確認操作結果。",
	AssessAI:               "初步研判，仍待查證。{summary}",
	AssessAIWithdrawn:      "初步研判，仍待查證。部分證據無法核對，研判待確認。",
	WithdrawnSummary:       "部分證據無法核對，研判待確認。",
	WithdrawnReply:         "我們正在查證您回報的狀況。",
	WithdrawnGap:           "部分證據無法核對。",
	WithdrawnStep:          "請重新核對可用證據。",

	GapEntryIncomplete:      "入口日誌尚未查完，無法確認所有候選。",
	GapNoDownstream:         "未找到可核對的下游事件，請確認跨服務關聯識別。",
	GapDownstreamIncomplete: "部分下游日誌尚待查證，不能據此判定服務故障。",
	GapEventConflict:        "共用事件識別碼的內容衝突，已保留各筆事件。",
	GapOutcomeConflict:      "同一次呼叫的結果衝突",
	GapCallLimit:            "呼叫數達上限",
	GapLinkLimit:            "關聯數達上限",
	GapCallLoop:             "呼叫循環或深度達上限",
	GapManyCallers:          "呼叫來源不唯一",
	GapSpreadLoop:           "傳播循環或深度達上限",
	GapNoFailure:            "缺乏可確認的失敗證據",
	GapCheckParameters:      "需同版程式核對組參數邏輯",
	GapTimeoutSide:          "等待下游逾時，故障端未確定",
	GapCheckChain:           "需核對最終回應與因果鏈",
	GapNoCalls:              "尚無可核對的呼叫紀錄",
	GapSupport:              "資料不足，請由工程人員協調查證",

	BasisTrace:     "完整追蹤碼相符",
	BasisPrefix:    "追蹤碼前綴相符",
	BasisErrorCode: "錯誤碼相符",
	BasisReference: "畫面參照相符",
	BasisService:   "服務相符",
	BasisTime:      "事發時間差",
	BasisEntry:     "入口查詢命中",
	EvidenceEvent:  "日誌事件",
	EvidenceLink:   "事件關聯",

	VersionUnavailable: "版本查證暫時無法完成，已保留原始事件。",
	VersionLimited:     "本次只查證前 32 筆事件的版本。",

	ProbeOK:     "連線成功。",
	ProbeFailed: "無法確認連線，請檢查來源設定。",

	RoleManual:     "人工協調",
	RoleDuty:       "當班工程師",
	RoleSubstitute: "代班工程師",

	NoticeIncidentFixed:     "{number} 關聯的系統異常已修復",
	NoticeAssigned:          "{number} 已指派給您",
	NoticeFirstSoon:         "{number} 首次回應即將到期",
	NoticeFirstOverdue:      "{number} 首次回應已逾期",
	NoticeResolutionSoon:    "{number} 處理期限即將到期",
	NoticeResolutionOverdue: "{number} 處理期限已逾期",

	ReasonRepairCheck: "以新操作重新核對修復結果",
	ReasonFeedback:    "工程人員已核對原始 AI 研判",
	ReplyPhone:        "{at} · 電話\n{body}",
	ReplyEmail:        "{at} · 電子郵件\n{body}",
	ReplyExternal:     "{at} · 外部管道\n{body}",
	ReplyInPerson:     "{at} · 當面\n{body}",
	CaseUndescribed:   "待查證的操作異常",
	FilePurged:        "已清除",

	// The version adapter writes these. adapters/knowledge.py keeps the same table.
	"version_dynamic_target":     "{service}：動態目標或識別碼無法靜態確認。",
	"version_no_raise":           "{service}：沒有可核對的同版錯誤碼拋出關聯。",
	"version_no_symbol":          "{service}：查無同版的堆疊符號或 API。",
	"version_unresolved_path":    "{service}：此版有尚未解析的程式路徑。",
	"version_no_location":        "{service}：目前沒有可讀且符合事件線索的程式位置。",
	"version_location_limit":     "{service}：程式查證已達上限，部分位置尚待核對。",
	"version_no_deployment":      "{service}：無可讀的事發部署紀錄。",
	"version_deployment_limit":   "{service}：僅列出前 16 個部署候選。",
	"version_ambiguous":          "{service}：多個版本並存，請補充實例或建置產物。",
	"version_no_snapshot":        "{service}：部署尚無正式快照。",
	"version_no_bundle":          "{service}：無法核對同版正式清單、快照或 CodeGraph。",
	"version_changed":            "{service}：部署或授權已變更，請重新讀取。",
	"version_no_grant":           "{service}：沒有相符的版本查證授權。",
	"version_lookup_failed":      "{service}：版本查證暫時無法完成。",
	"location_conversion":        "可能由 {exception} 轉換為 {code}",
	"location_message_send":      "可能經由 {channel} 送出訊息，待核對訊息 ID。",
	"location_message_receive":   "可能經由 {channel} 接收訊息，待核對訊息 ID。",
	"location_raises":            "此方法可能拋出 {code}，需核對執行分支。",
	"location_symbol":            "同版堆疊符號相符",
	"location_operation":         "同版 API 處理方法",
	"location_call":              "{caller} → {callee}，實際呼叫待核對。",
	"location_search":            "僅供查證，排名無法證明原因。",
	"deployment_confirmed":       "事發部署",
	"deployment_unconfirmed":     "尚待確認的部署",
	"basis_exception_conversion": "例外轉換",
	"basis_static_message":       "靜態訊息線索",
	"basis_static_propagation":   "靜態傳遞線索",
	"basis_raises":               "raises · 同版 CodeGraph",
	"basis_stack_symbol":         "堆疊符號",
	"basis_static_call":          "靜態呼叫 · CodeGraph",
	"basis_search":               "檢索候選 · {sources}",
	"basis_deployment_period":    "事件時間與部署區間",
}

type Params map[string]string

// Phrase is what an answer or a stored record keeps next to the sentence. The
// zero value stands for a sentence without a code.
type Phrase struct {
	Code   Code   `json:"code"`
	Params Params `json:"params,omitempty"`
}

// New takes the parameters as pairs of name and value.
func New(code Code, pairs ...string) Phrase {
	p := Phrase{Code: code}
	for i := 0; i+1 < len(pairs); i += 2 {
		if p.Params == nil {
			p.Params = Params{}
		}
		p.Params[pairs[i]] = pairs[i+1]
	}
	return p
}

// Text is the sentence as the service writes it.
func (p Phrase) Text() string {
	pairs := make([]string, 0, 2*len(p.Params))
	for name, value := range p.Params {
		if name == "service" && value == "" {
			value = UnknownService
		}
		pairs = append(pairs, "{"+name+"}", value)
	}
	return strings.NewReplacer(pairs...).Replace(texts[p.Code])
}

// Known keeps the code that an outside program sent only if it means exactly
// the sentence it came with.
func (p Phrase) Known(text string) Phrase {
	if p.Code == "" || p.Text() != text {
		return Phrase{}
	}
	return p
}

// Codes lists everything that an interface has to translate.
func Codes() map[Code]string { return texts }

// List keeps sentences and their codes in step, for answers that carry them as
// two parallel arrays.
type List struct {
	Texts []string
	Codes []Phrase
}

func Of(phrases ...Phrase) List {
	var l List
	for _, p := range phrases {
		l.Add(p)
	}
	return l
}

func (l *List) Add(p Phrase) { l.Append(p.Text(), p) }

func (l *List) Append(text string, p Phrase) {
	l.align()
	l.Texts, l.Codes = append(l.Texts, text), append(l.Codes, p)
}

// Records written before there were codes have fewer of them.
func (l *List) align() {
	for len(l.Codes) < len(l.Texts) {
		l.Codes = append(l.Codes, Phrase{})
	}
	l.Codes = l.Codes[:len(l.Texts):len(l.Texts)]
	l.Texts = l.Texts[:len(l.Texts):len(l.Texts)]
}

// Join returns a new list and leaves both of the old ones alone.
func (l List) Join(more List) List {
	l.align()
	more.align()
	l.Texts, l.Codes = append(l.Texts, more.Texts...), append(l.Codes, more.Codes...)
	return l
}

// Put writes a sentence and its code into an answer, replacing an earlier one.
func Put(data map[string]any, field string, p Phrase) {
	data[field], data[field+"Code"] = p.Text(), p.Code
	delete(data, field+"Params")
	if len(p.Params) > 0 {
		data[field+"Params"] = p.Params
	}
}
