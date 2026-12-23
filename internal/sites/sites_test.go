package sites

import "testing"

func TestGrantsStaySeparateAndStrict(t *testing.T) {
	const hook = `{"tenantId":"demo","id":"ops","kind":"webhook","endpoint":"https://hook.example.test/in","credential":"synthetic"}`
	t.Setenv(string(Notify), "["+hook+"]")
	if s, err := Find(Notify, "demo", "ops"); err != nil || s.Kind != Webhook {
		t.Fatalf("got %+v, %v", s, err)
	}
	for _, c := range []struct {
		group      Group
		tenant, id string
	}{{Notify, "other", "ops"}, {Notify, "demo", "missing"}, {Recognition, "demo", "ops"}} {
		if _, err := Find(c.group, c.tenant, c.id); err == nil {
			t.Errorf("unexpected grant for %+v", c)
		}
	}
	for name, raw := range map[string]string{
		"unsigned webhook":  `{"tenantId":"demo","id":"x","kind":"webhook","endpoint":"https://hook.example.test"}`,
		"plain remote http": `{"tenantId":"demo","id":"x","kind":"webhook","endpoint":"http://hook.example.test","credential":"s"}`,
		"plain remote mail": `{"tenantId":"demo","id":"x","kind":"email","endpoint":"smtp://mail.example.test:25","from":"a@example.test"}`,
		"mail header":       `{"tenantId":"demo","id":"x","kind":"email","endpoint":"smtps://mail.example.test:465","from":"a@example.test\r\nBcc: b@example.test"}`,
		"wrong group":       `{"tenantId":"demo","id":"x","kind":"ocr","endpoint":"https://ocr.example.test"}`,
		"unknown field":     `{"tenantId":"demo","id":"x","kind":"webhook","endpoint":"https://hook.example.test","credential":"s","extra":1}`,
		"duplicate":         hook,
	} {
		t.Setenv(string(Notify), "["+hook+","+raw+"]")
		if _, err := Find(Notify, "demo", "ops"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
