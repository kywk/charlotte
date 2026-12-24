// Command charlotte-preflight checks the four CH-43 deployment grants offline.
// Never print grant fields or raw errors, which can include credentials and URLs.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"charlotte/internal/analysis"
	"charlotte/internal/sites"
)

func main() {
	if !check(os.Getenv("CHARLOTTE_PREFLIGHT_TENANT"), os.Stdout) {
		os.Exit(1)
	}
}

func check(tenant string, out io.Writer) bool {
	if strings.TrimSpace(tenant) == "" {
		fmt.Fprintln(out, "CHARLOTTE_PREFLIGHT_TENANT required")
		return false
	}
	var grants []analysis.Site
	raw := os.Getenv("CHARLOTTE_ANALYSIS_SITES")
	if raw != "" && json.Unmarshal([]byte(raw), &grants) != nil {
		fmt.Fprintln(out, "analysis invalid")
		return false
	}
	status := map[string]string{}
	seen := map[analysis.Provider]bool{}
	for _, grant := range grants {
		if grant.TenantID != tenant {
			continue
		}
		p := analysis.Provider{Mode: grant.Mode, Endpoint: grant.Endpoint, Project: grant.Project,
			Alias: grant.Alias, Model: grant.Model, CredentialRef: grant.CredentialRef, TimeoutMs: 30000}
		if !p.Valid() {
			fmt.Fprintln(out, "analysis invalid")
			return false
		}
		// A provider cannot select between two grants differing only in secrets
		// or card URLs. Always reject this ambiguity before calling Open.
		if seen[p] {
			status[p.Mode] = "duplicate"
			continue
		}
		seen[p] = true
		if _, err := analysis.Open(tenant, p); err != nil || p.Mode != analysis.ModeA2A && grant.CardURL != "" {
			status[p.Mode] = "invalid"
		} else if status[p.Mode] == "" {
			status[p.Mode] = "ok"
		}
	}
	list, err := sites.List(sites.Recognition, tenant)
	if err != nil {
		status[sites.Multimodal] = "invalid"
	}
	for _, site := range list {
		if site.Kind != sites.Multimodal {
			continue
		}
		if _, err := sites.ModelSource(site.Endpoint, site.Model, site.Credential); err != nil {
			status[sites.Multimodal] = "invalid"
			break
		}
		status[sites.Multimodal] = "ok"
	}
	ok := true
	for _, mode := range []string{analysis.ModeLLM, analysis.ModeA2A, analysis.ModeCorgi, sites.Multimodal} {
		if status[mode] == "" {
			status[mode] = "missing"
		}
		fmt.Fprintln(out, mode, status[mode])
		ok = ok && status[mode] == "ok"
	}
	return ok
}
