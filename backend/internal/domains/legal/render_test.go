package legal

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db"
)

func TestSeedLegalDocumentDigestsMatch(t *testing.T) {
	t.Parallel()
	raw, err := db.Migrations.ReadFile("migrations/00001_init_schemas.sql")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?s)\(\s*'(terms|privacy)',\s*'([^']+)',\s*'published',\s*(false|true),\s*'([^']+)',\s*'(\{.*?\})'::jsonb,\s*'([0-9a-f]{64})'`)
	matches := re.FindAllSubmatch(raw, -1)
	if len(matches) != 2 {
		t.Fatalf("expected 2 legal document seeds in 00001_init_schemas.sql, found %d", len(matches))
	}
	for _, m := range matches {
		slug, version, effectiveDate := string(m[1]), string(m[2]), string(m[4])
		requireReread := string(m[3]) == "true"
		wantDigest := string(m[6])
		var translations map[string]LocaleContent
		if err := json.Unmarshal(m[5], &translations); err != nil {
			t.Fatalf("%s json unmarshal: %v", slug, err)
		}
		gotDigest, err := ComputePublicationDigest(slug, version, effectiveDate, requireReread, nil, translations)
		if err != nil {
			t.Fatalf("%s ComputePublicationDigest: %v", slug, err)
		}
		if gotDigest != wantDigest {
			t.Fatalf("%s seed digest mismatch: sql=%s computed=%s", slug, wantDigest, gotDigest)
		}
		if slug == "terms" {
			if strings.Contains(translations["zh-CN"].Markdown, "使用本服务即表示") || strings.Contains(translations["en-US"].Markdown, "By using this service") {
				t.Fatalf("terms seed still contains implicit consent phrasing")
			}
		}
	}
}
