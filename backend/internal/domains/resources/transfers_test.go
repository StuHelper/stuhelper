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

func TestStreamResponses(t *testing.T) {
	zip := streamOp("/", "downloadResourcePackage").Responses
	if zip["206"] != nil || len(zip["200"].Content) != 1 || zip["200"].Content["application/zip"] == nil {
		t.Fatal(zip)
	}
	for _, id := range []string{"downloadResourceFile", "previewResourceFile", "previewAdminResourceFile", "previewManagedResourceFile"} {
		file := streamOp("/", id).Responses
		for _, status := range []string{"200", "206"} {
			if file[status] == nil || file[status].Content["application/octet-stream"] == nil {
				t.Fatal(id, status)
			}
		}
	}
}
