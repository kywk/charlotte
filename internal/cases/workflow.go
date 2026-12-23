package cases

import (
	"slices"
	"strings"
	"time"

	"charlotte/internal/identity"
)

type Action struct {
	Action   string `json:"action"`
	Reason   string `json:"reason,omitempty"`
	TeamID   string `json:"teamId,omitempty"`
	OwnerID  string `json:"ownerId,omitempty"`
	Priority string `json:"priority,omitempty"`
}

type Assignment struct {
	CaseID  string `json:"caseId"`
	Version int64  `json:"version"`
	TeamID  string `json:"teamId"`
	OwnerID string `json:"ownerId,omitempty"`
}

type Batch struct {
	Assignments []Assignment `json:"assignments"`
}

type Reply struct {
	Channel     string    `json:"channel"`
	Body        string    `json:"body"`
	Confirmed   bool      `json:"confirmed"`
	ContactedAt time.Time `json:"contactedAt"`
}

type State struct {
	Status       string     `json:"status"`
	Priority     string     `json:"priority"`
	TeamID       string     `json:"teamId"`
	OwnerID      string     `json:"ownerId"`
	FirstReplyAt *time.Time `json:"firstReplyAt,omitempty"`
	ResolvedAt   *time.Time `json:"resolvedAt,omitempty"`
}

// The caller checks team scope and target membership. OwnerID identifies a user.
func (st State) check(a identity.Actor, op string) error {
	lead := slices.Contains(a.Roles, "support_lead") || slices.Contains(a.Roles, "engineering_lead")
	support := slices.Contains(a.Roles, "support") || slices.Contains(a.Roles, "support_lead")
	if a.UserID == "" || !(support || lead || slices.Contains(a.Roles, "engineer")) {
		return fail(403, "forbidden")
	}
	own := st.OwnerID == "" || st.OwnerID == a.UserID
	active := st.Status == "new" || st.Status == "queued" || st.Status == "working" || st.Status == "waiting" || st.Status == "pending_reply"
	contacted := st.FirstReplyAt != nil && !st.FirstReplyAt.IsZero()
	var permitted, valid bool
	switch op {
	case "assign":
		permitted, valid = lead || (support && own), st.Status == "new" || st.Status == "queued"
	case "claim":
		permitted, valid = own, st.Status == "new" || st.Status == "queued"
	case "transfer":
		permitted, valid = lead || own, st.Status == "working" || st.Status == "queued"
	case "start":
		permitted, valid = own, st.Status == "new" || st.Status == "queued" || st.Status == "waiting"
	case "request_clues":
		permitted, valid = own || lead, st.Status == "new" || st.Status == "working"
	case "submit_result":
		permitted, valid = own || lead, st.Status == "working"
	case "return":
		permitted, valid = support, st.Status == "pending_reply"
	case "reply":
		permitted, valid = support, active || st.Status == "resolved"
	case "resolve":
		permitted, valid = support, contacted && (st.Status == "pending_reply" || st.Status == "working" && (own || lead))
	case "close":
		permitted, valid = support, contacted && st.Status == "resolved" && st.ResolvedAt != nil
	case "reopen":
		permitted, valid = support, st.Status == "closed"
	case "note":
		permitted, valid = true, active || st.Status == "resolved"
	case "reprioritize":
		permitted, valid = support || lead, active
	default:
		return fail(400, "invalid_action")
	}
	if !permitted {
		return fail(403, "forbidden")
	}
	if !valid {
		return fail(409, "invalid_transition")
	}
	return nil
}

func (st State) Allowed(a identity.Actor) []string {
	allowed := []string{}
	for _, op := range []string{"assign", "claim", "transfer", "start", "request_clues", "submit_result", "return", "reply", "resolve", "close", "reopen", "note", "reprioritize"} {
		if st.check(a, op) == nil {
			allowed = append(allowed, op)
		}
	}
	return allowed
}

func (st *State) Apply(a identity.Actor, action Action, now time.Time) error {
	if action.Action == "reply" {
		return fail(400, "invalid_action")
	}
	if err := st.check(a, action.Action); err != nil {
		return err
	}
	switch action.Action {
	case "return", "close", "reopen", "note":
		if strings.TrimSpace(action.Reason) == "" {
			return fail(400, "reason_required")
		}
	}
	switch action.Action {
	case "assign", "transfer":
		if strings.TrimSpace(action.TeamID) == "" {
			return fail(400, "team_required")
		}
		st.Status, st.TeamID, st.OwnerID = "queued", action.TeamID, action.OwnerID
	case "claim", "start":
		st.Status, st.OwnerID = "working", a.UserID
	case "request_clues":
		st.Status = "waiting"
	case "submit_result":
		st.Status = "pending_reply"
	case "return":
		st.Status = "working"
	case "resolve":
		st.Status, st.ResolvedAt = "resolved", &now
	case "close":
		st.Status = "closed"
	case "reopen":
		st.Status, st.OwnerID = "working", a.UserID
		st.FirstReplyAt, st.ResolvedAt = nil, nil
	case "reprioritize":
		switch action.Priority {
		case "P1", "P2", "P3", "P4":
			st.Priority = action.Priority
		default:
			return fail(400, "invalid_priority")
		}
	}
	return nil
}

func (st *State) RecordReply(a identity.Actor, reply Reply) error {
	if err := st.check(a, "reply"); err != nil {
		return err
	}
	if !reply.Confirmed || reply.ContactedAt.IsZero() || strings.TrimSpace(reply.Body) == "" {
		return fail(400, "invalid_reply")
	}
	switch reply.Channel {
	case "phone", "email", "external", "in_person":
	default:
		return fail(400, "invalid_reply")
	}
	if st.FirstReplyAt == nil || reply.ContactedAt.Before(*st.FirstReplyAt) {
		st.FirstReplyAt = &reply.ContactedAt
	}
	return nil
}
