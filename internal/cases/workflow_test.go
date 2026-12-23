package cases

import (
	"testing"
	"time"

	"charlotte/internal/identity"
)

func TestWorkflowEngineeringHandoff(t *testing.T) {
	support := identity.Actor{Session: identity.Session{UserID: "s", Roles: []string{"support"}}}
	engineer := identity.Actor{Session: identity.Session{UserID: "e", Roles: []string{"engineer"}}}
	st := State{Status: "working", OwnerID: support.UserID}
	now := time.Unix(1000, 0)
	if err := st.Apply(support, Action{Action: "transfer", TeamID: "engineering"}, now); err != nil {
		t.Fatal(err)
	}
	if st.Status != "queued" || st.OwnerID != "" || st.TeamID != "engineering" {
		t.Fatal("incorrect transfer")
	}
	for _, op := range []string{"claim", "request_clues", "start", "submit_result"} {
		if err := st.Apply(engineer, Action{Action: op}, now); err != nil {
			t.Fatalf("%s: %v", op, err)
		}
	}
	reply := Reply{Confirmed: true, Channel: "email", Body: "確認結果", ContactedAt: now}
	if st.RecordReply(engineer, reply) == nil || st.FirstReplyAt != nil {
		t.Fatal("engineer recorded external reply")
	}
	if err := st.Apply(support, Action{Action: "return", Reason: "請再查證"}, now); err != nil {
		t.Fatal(err)
	}
	if st.Status != "working" || st.OwnerID != engineer.UserID {
		t.Fatal("lost engineer on return")
	}
}
