package cases

import "testing"

func TestParseIntake(t *testing.T) {
	for _, want := range []Clues{
		{Message: "14:03 E-17 送出失敗 Trace ab12cd", OriginalTime: "14:03", ErrorCode: "E-17", TracePrefix: "ab12cd"},
		{Message: "追蹤碼：ab12cd34 錯誤碼：PAY_42", TracePrefix: "ab12cd34", ErrorCode: "PAY_42"},
		{Message: "2026-01-02T01:02:03+08:00 traceId=ab12cd34567890ef", OriginalTime: "2026-01-02T01:02:03+08:00", TimeZone: "+08:00", OccurredAt: "2026-01-01T17:02:03Z", TraceID: "ab12cd34567890ef"},
		{Message: "按下送出後沒有回應"},
	} {
		if got := parseIntake(want.Message); got != want {
			t.Errorf("parseIntake(%q) = %+v, want %+v", want.Message, got, want)
		}
	}
}
