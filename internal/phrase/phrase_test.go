package phrase

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

const list = "../../web/locales.codes.json"

var names = regexp.MustCompile(`\{(\w+)\}`)

func placeholders(text string) []string {
	found := names.FindAllString(text, -1)
	slices.Sort(found)
	return slices.Compact(found)
}

// The interfaces check their translations against this list. Run the test with
// UPDATE_CODES=1 after a change here.
func TestCodeListMatches(t *testing.T) {
	want, err := json.MarshalIndent(slices.Sorted(maps.Keys(Codes())), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if os.Getenv("UPDATE_CODES") == "1" {
		if err = os.WriteFile(list, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(list)
	if err != nil || string(got) != string(want) {
		t.Fatalf("%s is out of date (%v)", list, err)
	}
	for code, text := range Codes() {
		if !regexp.MustCompile(`^[a-z]+(_[a-z]+)+$`).MatchString(string(code)) || text == "" {
			t.Errorf("%q: %q", code, text)
		}
	}
}

func TestTranslationsUseTheSameParameters(t *testing.T) {
	files, err := filepath.Glob("../../web/locales/*/server.json")
	if err != nil || len(files) == 0 {
		t.Fatal("no translations", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var translated map[Code]string
		if err = json.Unmarshal(raw, &translated); err != nil {
			t.Fatal(file, err)
		}
		for code, text := range Codes() {
			if got := translated[code]; !slices.Equal(placeholders(got), placeholders(text)) {
				t.Errorf("%s %s: %q for %q", file, code, got, text)
			}
		}
	}
}

// The adapter is deployed on its own, so it repeats its part of the table.
func TestAdapterTableMatches(t *testing.T) {
	raw, err := os.ReadFile("../../adapters/knowledge.py")
	if err != nil {
		t.Fatal(err)
	}
	rows := regexp.MustCompile(`(?m)^    "(\w+)": "(.*)",$`).FindAllStringSubmatch(string(raw), -1)
	if len(rows) < 20 {
		t.Fatal("no table in the adapter")
	}
	for _, row := range rows {
		if texts[Code(row[1])] != row[2] {
			t.Errorf("%s: %q is not %q", row[1], row[2], texts[Code(row[1])])
		}
	}
}

func TestText(t *testing.T) {
	for want, p := range map[string]Phrase{
		"CS-000007 已指派給您":                     New(NoticeAssigned, "number", "CS-000007"),
		"gateway：部署尚無正式快照。":                   New("version_no_snapshot", "service", "gateway"),
		"未知服務：部署尚無正式快照。":                      New("version_no_snapshot", "service", ""),
		"2026-01-02T00:00:00Z · 電話\n{at} 已說明": New(ReplyPhone, "at", "2026-01-02T00:00:00Z", "body", "{at} 已說明"),
	} {
		if got := p.Text(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
		if p.Known(want).Code != p.Code || p.Known(want+"。").Code != "" {
			t.Errorf("%s accepts another sentence", p.Code)
		}
	}
	if (Phrase{Code: "invented"}).Known("任意文字").Code != "" {
		t.Error("an unknown code was accepted")
	}
}

func TestListKeepsOldTextsAligned(t *testing.T) {
	old := List{Texts: []string{"舊缺口", "另一個"}}
	all := old.Join(Of(New(GapNoFailure)))
	if len(all.Texts) != 3 || len(all.Codes) != 3 || all.Codes[1].Code != "" || all.Codes[2].Code != GapNoFailure {
		t.Fatalf("%+v", all)
	}
	other := old.Join(Of(New(GapCallLimit)))
	if all.Texts[2] != "缺乏可確認的失敗證據" || other.Texts[2] != "呼叫數達上限" || len(old.Texts) != 2 {
		t.Fatal("lists share memory")
	}
	data := map[string]any{}
	Put(data, "title", New(NoticeAssigned, "number", "CS-000001"))
	Put(data, "title", New(ProbeOK))
	if len(data) != 2 || data["titleCode"] != ProbeOK || data["title"] != "連線成功。" {
		t.Fatalf("%+v", data)
	}
}
