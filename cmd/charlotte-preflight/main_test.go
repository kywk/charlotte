package main

import (
	"strings"
	"testing"
)

func TestPreflight(t *testing.T) {
	const llm = `{"tenantId":"demo","mode":"llm","endpoint":"https://llm.example.test/v1","model":"synthetic"}`
	const agent = `{"tenantId":"demo","mode":"a2a","endpoint":"https://agent.example.test/api","cardUrl":"https://agent.example.test/card"}`
	const gateway = `{"tenantId":"demo","mode":"corgi","endpoint":"https://gateway.example.test","project":"project-1","alias":"test","credentialRef":"ref","credential":"synthetic"}`
	const image = `[{"tenantId":"demo","kind":"multimodal","id":"vision","endpoint":"https://image.example.test/v1","model":"synthetic"}]`
	const grants = "[" + llm + "," + agent + "," + gateway + "]"
	for _, tc := range []struct {
		name, tenant, config, vision, want string
	}{
		{"complete", "demo", grants, image, "llm ok\na2a ok\ncorgi ok\nmultimodal ok\n"},
		{"other tenant", "other", grants, image, "corgi missing"},
		{"ambiguous", "demo", "[" + llm + "," + llm + "]", image, "llm duplicate"},
		{"wrong card", "demo", strings.Replace(grants, "agent.example.test/card", "other.example.test/card", 1), image, "a2a invalid"},
		{"no credential", "demo", strings.Replace(grants, `,"credential":"synthetic"`, "", 1), image, "corgi invalid"},
		{"bad model host", "demo", grants, strings.Replace(image, "image.", "image_1.", 1), "multimodal invalid"},
		{"malformed", "demo", grants + "synthetic", image, "analysis invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CHARLOTTE_ANALYSIS_SITES", tc.config)
			t.Setenv("CHARLOTTE_RECOGNITION_SITES", tc.vision)
			var out strings.Builder
			ok := check(tc.tenant, &out)
			if ok != (tc.name == "complete") || !strings.Contains(out.String(), tc.want) ||
				strings.Contains(out.String(), "synthetic") || strings.Contains(out.String(), "example.test") {
				t.Fatalf("unexpected status %t: %s", ok, out.String())
			}
		})
	}
}
