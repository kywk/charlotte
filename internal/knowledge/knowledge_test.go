package knowledge

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"charlotte/internal/sites"
)

func TestMaskKnownIdentifiers(t *testing.T) {
	mask := NewMask("聯絡人：王小明先生0912-345-678 分機 731，Li Wu (demo.user@example.test) LINE: wu_77",
		[]string{"A12", "REF-2026-01", "7f3a9c", ""})
	for _, text := range []string{"王小明", "王小明先生", "0912345678", "0912 345 678", "０９１２３４５６７８", "731", "Li", "wu", "demo.user",
		"demo.user@example.test", "wu_77", "a12", "Ａ12", "ref-2026-01", "7F3A9C"} {
		for _, sentence := range []string{"客戶" + text + "回報失敗", "前 " + text + " " + text + "_" + text + " 後"} {
			got := mask(sentence)
			if strings.Contains(strings.ToLower(fold(got)), strings.ToLower(fold(text))) || !strings.Contains(got, hidden) {
				t.Errorf("%s left in %q", text, got)
			}
		}
	}
	for _, text := range []string{"請電話聯絡先生確認", "click 按鈕後回應 A123", "錯誤碼 E-17 逾時 7310 毫秒", "重新整理頁面，再送出一次。"} {
		if got := mask(text); got != text {
			t.Errorf("overmasked %q to %q", text, got)
		}
	}
	if got := NewMask("", nil)("寄到 a@example.test"); got != "寄到 "+hidden {
		t.Errorf("without a case: %q", got)
	}
}

func TestLiteralScore(t *testing.T) {
	const doc = "送出申請失敗\n畫面顯示錯誤碼 E-17，重新整理無效。" + hidden
	for query, want := range map[string]bool{"申請送出後失敗": true, "e-17": true, "系統回報 E-17 無法使用帳務功能": true, "Ｅ-17": true,
		"E-170": false, "E-1": false, "帳務報表匯出缺漏": false, "申請書列印版面跑掉了": false, "遮罩": false, hidden: false, "？！": false} {
		if got := NewQuery(query).Score(doc); (got > 0) != want {
			t.Errorf("%q: score %v", query, got)
		}
	}
	if q := NewQuery("申請 E-17"); q.Score("錯誤碼 E-17") <= q.Score("申請失敗") {
		t.Error("an exact code must outrank words")
	}
	if got := Fuse([]string{"a", "b", "c"}, []string{"c", "d"}); !slices.Equal(got, []string{"c", "a", "b", "d"}) {
		t.Errorf("fused %v", got)
	}
}

func TestEmbedRejectsUnusableVectors(t *testing.T) {
	var body string
	status := 200
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" || r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer server.Close()
	site := sites.Site{ID: "v", Kind: sites.Vectors, Endpoint: server.URL + "/v1/", Model: "m", Dimensions: 2, Credential: "synthetic"}
	body = `{"data":[{"index":0,"embedding":[0.5,-1]}]}`
	if got, err := Embed(t.Context(), site, "x"); err != nil || got != "[0.5,-1]" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, body = range []string{`{}`, `{"data":[{"embedding":[1]}]}`, `{"data":[{"embedding":[1,2,3]}]}`, `{"data":[{"embedding":[1,null]}]}`,
		`{"data":[{"embedding":[1,1e39]}]}`, `{"data":[{"embedding":[0,0]}]}`, `{"data":[{"embedding":[1,NaN]}]}`} {
		if _, err := Embed(t.Context(), site, "x"); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
	body = `{"data":[{"embedding":[1,1]}]}`
	for _, status = range []int{302, 500} {
		if _, err := Embed(t.Context(), site, "x"); err == nil {
			t.Errorf("accepted status %d", status)
		}
	}
}
