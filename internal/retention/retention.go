// Package retention defines what expires and the periods a deployment allows.
package retention

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
)

// Drafts and attachments age from their last change. Contact, evidence, analysis
// and case age from the day the case was closed, so open work never loses data.
// Knowledge ages from its review, a proposal nobody reviewed from the day it was
// made, audit from the event.
var Categories = []string{"draft", "attachment", "contact", "evidence", "analysis", "case", "knowledge", "proposal", "audit"}

type Grant struct {
	TenantID string `json:"tenantId"`
	Category string `json:"category"`
	MinDays  int    `json:"minDays"`
	MaxDays  int    `json:"maxDays"`
}

const maxDays = 36500

var errGrants = errors.New("retention: invalid grants")

// Grants lists the periods approved for a tenant. A category without a grant
// cannot be configured, and an unconfigured category is never deleted.
func Grants(tenant string) ([]Grant, error) {
	raw := os.Getenv("CHARLOTTE_RETENTION")
	if raw == "" {
		return nil, nil
	}
	var all, own []Grant
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&all) != nil || d.Decode(new(any)) != io.EOF {
		return nil, errGrants
	}
	seen := map[[2]string]bool{}
	for _, g := range all {
		key := [2]string{g.TenantID, g.Category}
		if seen[key] || strings.TrimSpace(g.TenantID) == "" || !slices.Contains(Categories, g.Category) ||
			g.MinDays < 1 || g.MaxDays < g.MinDays || g.MaxDays > maxDays {
			return nil, errGrants
		}
		seen[key] = true
		if g.TenantID == tenant {
			own = append(own, g)
		}
	}
	return own, nil
}

// Allowed reports whether every requested period is within its grant.
func Allowed(tenant string, days map[string]int) bool {
	grants, err := Grants(tenant)
	if err != nil {
		return false
	}
	for category, n := range days {
		if !slices.ContainsFunc(grants, func(g Grant) bool {
			return g.Category == category && n >= g.MinDays && n <= g.MaxDays
		}) {
			return false
		}
	}
	return true
}
