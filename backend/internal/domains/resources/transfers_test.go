package resources

import "testing"

func TestParseRange(t *testing.T) {
	for _, tc := range []struct {
		span            string
		size, offset, n int64
		invalid         bool
	}{
		{"", 10, 0, 10, false}, {"bytes=0-0", 10, 0, 1, false}, {"bytes=9-", 10, 9, 1, false}, {"bytes=-20", 10, 0, 10, false}, {"bytes=1-99", 10, 1, 9, false},
		{"bytes=-0", 10, 0, 0, true}, {"bytes=1-0", 10, 0, 0, true}, {"bytes=10-", 10, 0, 0, true}, {"bytes=-1", 0, 0, 0, true}, {"bytes=1-3,4-5", 10, 0, 0, true},
		{"bytes=9223372036854775808-", 10, 0, 0, true}, {"items=0-1", 10, 0, 0, true},
	} {
		start, n, err := parseRange(tc.span, tc.size)
		if (err != nil) != tc.invalid || start != tc.offset || n != tc.n {
			t.Error(tc, start, n, err)
		}
	}
}
