package identity

import "testing"

func TestOIDCInput(t *testing.T) {
	for _, bad := range []string{"https://other.example", "///host", "/\\other", "/%2fother", "/a\r\nb"} {
		if returnPath(bad) != "/" {
			t.Fatal("unsafe redirect", bad)
		}
	}

	if normalizeUsername(" DeLeTeD_name ") != "" {
		t.Fatal("reserved OIDC username")
	}
}
