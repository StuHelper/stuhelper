package groups

import "testing"

func TestInviteRevocationAfterArchive(t *testing.T) {
	for _, tc := range []struct {
		state, role string
		owner, want bool
	}{
		{"archived", "admin", false, false}, {"archived", "owner", true, true}, {"published", "admin", false, true},
		{"archived", "owner", false, false}, {"removed", "owner", true, false}, {"published", "member", false, false},
	} {
		if canRevokeInvite(tc.state, tc.role, tc.owner) != tc.want {
			t.Error(tc)
		}
	}
}
