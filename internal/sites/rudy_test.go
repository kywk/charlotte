package sites

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestModelSource(t *testing.T) {
	for endpoint, want := range map[string]string{
		"https://model.example.test/v1/":  "https://model.example.test/v1",
		"https://model.example.test./v1":  "https://model.example.test/v1",
		"https://10.1.2.3/v1":             "https://10.1.2.3/v1",
		"https://127.0.0.1:8443/v1":       "https://127.0.0.1:8443/v1",
		"http://localhost:8080/v1":        "http://localhost:8080/v1",
		"https://model_one.example.test/": "",
		"https://169.254.169.254/v1":      "",
		"http://model.example.test%zz":    "",
	} {
		s, err := ModelSource(endpoint, " synthetic ", "top-secret")
		if want == "" {
			if err != ErrNotAuthorized {
				t.Errorf("%s: accepted", endpoint)
			}
			continue
		}
		if err != nil || s.Endpoint != want || s.Model != "synthetic" || strings.Contains(s.CredentialRef, "secret") {
			t.Errorf("%s: %q %v", endpoint, s.Endpoint, err)
		}
	}
	if s, err := ModelSource("https://model.example.test", "synthetic", ""); err != nil || s.CredentialRef != "" {
		t.Error("an endpoint without a credential needs no reference")
	}
}

// The standard library reads the proxy settings once per process.
func TestModelSourceProxy(t *testing.T) {
	const proxy = "http://10.0.0.8:3128"
	if os.Getenv("CHARLOTTE_PROXY_CASE") == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestModelSourceProxy$")
		cmd.Env = append(os.Environ(), "CHARLOTTE_PROXY_CASE=1", "HTTPS_PROXY="+proxy, "NO_PROXY=direct.example.test")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	s, err := ModelSource("https://model.example.test/v1", "synthetic", "")
	if err != nil || s.Network.ProxyURL != proxy || !slices.Contains(s.Network.PrivateHTTPEndpoints, proxy) {
		t.Fatalf("proxy ignored: %q %v", s.Network.ProxyURL, err)
	}
	if s, err = ModelSource("https://direct.example.test/v1", "synthetic", ""); err != nil || s.Network.ProxyURL != "" {
		t.Fatalf("exclusion ignored: %q %v", s.Network.ProxyURL, err)
	}
}
