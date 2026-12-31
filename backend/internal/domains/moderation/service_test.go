package moderation

import "testing"

func TestAdverseIsAttributedToTheAffectedObject(t *testing.T) {
	for _, tc := range []struct {
		kind, action, state string
		want                bool
	}{
		{"review_append", "approve", "hidden", false}, {"review_append", "reject", "removed", false},
		{"review_append", "hide", "hidden", false}, {"wiki_report", "reject", "hidden", false},
		{"wiki_submit", "reject", "removed", false}, {"review_report", "approve", "hidden", true},
		{"review", "hide", "hidden", true}, {"review", "reject", "removed", true}, {"review_reply", "approve", "published", false},
	} {
		task := Task{ContentKind: tc.kind, TargetRevision: 1}
		if got := adverse(task, Decision{Action: tc.action}, 2, tc.state); got != tc.want {
			t.Error(tc, got)
		}
		if adverse(task, Decision{Action: tc.action}, 1, tc.state) {
			t.Error("unchanged revision", tc)
		}
		task.AppealDecisionID = "decision"
		if adverse(task, Decision{Action: tc.action}, 2, tc.state) {
			t.Error("appeal of an appeal", tc)
		}
	}
}

func TestNicknamePolicyOnlyStrengthens(t *testing.T) {
	levels := []string{"allow", "refer", "reject"}
	for i, action := range levels {
		for j, rule := range levels {
			base := ContentPolicyDecision{Action: action, Reason: "default"}
			if got := nicknamePolicy(base, true, rule); got.Action != levels[max(i, j)] {
				t.Fatal(action, rule, got)
			}
			if got := nicknamePolicy(base, false, rule); got.Action != action {
				t.Fatal(action, rule, got)
			}
		}
	}
}
