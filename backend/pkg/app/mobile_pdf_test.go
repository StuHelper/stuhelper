package app

import (
	"bytes"
	imagepng "image/png"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/testpdf"
)

func TestMobilePublishedPDFPage(t *testing.T) {
	db, store := wp02DB(t, true)
	gate := &mockEligibilityExt{cap: "test.eligibility", blocked: map[string][]string{}}
	_, admin, member := buildStorageTestAPI(t, db, store, gate)
	source := testpdf.TwoPages("")
	upload := uploadResourceAsset(t, member, "lecture.pdf", source)
	body := wp02Body(t, db, upload.Asset, "restricted", "unknown")
	draft := decode[resourceResult](t, member.do("POST", resourceList, body, 200))
	sub := decode[resourceResult](t, member.do("POST", "resources/"+draft.ID+"/submit", rev1, 200))
	admin.do("POST", decisionPath(sub.Task), `{"action":"approve","expected_revision":1}`, 200)
	pair := decode[auth.TokenPair](t, member.do("POST", "auth/tokens", strings.Replace(localDevice, "native", "miniprogram", 1), 200))
	mp := mobileClient(t, member.api, pair)
	item := "resources/" + draft.Code
	detail := decode[struct {
		Version struct{ Files []struct{ ID string } }
	}](t, mp.do("GET", item, "", 200))
	if len(detail.Version.Files) != 1 {
		t.Fatal("expected one published document")
	}
	path := item + "/files/" + detail.Version.Files[0].ID + "/preview?school=east"
	original := member.do("GET", path, "", 200)
	if !bytes.Equal(original.Body.Bytes(), source) {
		t.Fatal("unpaged readers must receive the original PDF")
	}
	page := mp.do("GET", path+"&pdf_page=2", "", 200)
	if page.Header().Get("Content-Type") != "image/png" || page.Header().Get("X-StuHelper-PDF-Pages") != "2" ||
		page.Header().Get("Cache-Control") != "no-store" || page.Header().Get("X-StuHelper-Delivery-Purpose") != "memory_only" {
		t.Fatalf("unexpected page headers: %v", page.Header())
	}
	decoded, err := imagepng.Decode(page.Body)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != 2*decoded.Bounds().Dy() {
		t.Fatal("expected the second landscape page")
	}
	mp.do("GET", path+"&pdf_page=3", "", 422)
	gate.blocked["resources.download.restricted"] = []string{"membership"}
	mp.do("GET", path+"&pdf_page=1", "", 403)
}
