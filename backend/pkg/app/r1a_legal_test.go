package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/legal"
)

func TestR1aLegalCMSImmutabilitySanitizationAndVariables(t *testing.T) {
	t.Parallel()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root := client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	anon := client{t: t, api: api}

	// 1. Seeded terms & privacy v2026-01 digests are valid and readable publicly across locales (including ar-EG).
	pubTerms := decode[legal.PublicLegalDocument](t, anon.do("GET", "legal/documents/terms?locale=ar-EG", "", 200))
	if pubTerms.Version != "v2026-01" || pubTerms.Locale != "ar-EG" || pubTerms.Fallback || pubTerms.Digest == "" {
		t.Fatalf("unexpected seeded terms ar-EG: %+v", pubTerms)
	}
	// Unknown locale falls back to zh-CN.
	pubFallback := decode[legal.PublicLegalDocument](t, anon.do("GET", "legal/documents/privacy?locale=de-DE", "", 200))
	if pubFallback.Locale != "zh-CN" || !pubFallback.Fallback {
		t.Fatalf("expected zh-CN fallback, got %+v", pubFallback)
	}

	// 2. DB immutability trigger MUST block editing or deleting a published version!
	if _, err := owner.Exec(t.Context(), `UPDATE platform.legal_document_versions SET translations='{}'::jsonb WHERE slug='terms' AND version='v2026-01'`); err == nil {
		t.Fatal("DB trigger failed to block UPDATE on published legal version")
	}
	if _, err := owner.Exec(t.Context(), `DELETE FROM platform.legal_document_versions WHERE slug='terms' AND version='v2026-01'`); err == nil {
		t.Fatal("DB trigger failed to block DELETE on published legal version")
	}

	// 3. Create a legal template variable and verify interpolation + snapshot freezing.
	root.do("POST", "admin/legal/variables", `{"key":"support_email","description":"Support Email","value":"help@stuhelper.example","reason":"setup"}`, 200)

	// 4. Draft with missing locales is NOT ready to publish; draft stays 404 publicly.
	root.do("POST", "admin/legal/documents/terms/versions", `{"version":"v2026-02","effective_date":"2026-03-01","translations":{"zh-CN":{"title":"条款 v2","markdown":"# 条款\n\n联系 {{support_email}}"}},"reason":"draft"}`, 200)
	anon.do("GET", "legal/documents/terms/versions/v2026-02", "", 404)
	incomplete := decode[legal.LegalPreviewResult](t, root.do("POST", "admin/legal/documents/terms/versions/v2026-02/preview", "", 200))
	if incomplete.ReadyToPublish || len(incomplete.Issues) == 0 {
		t.Fatalf("expected missing locale issues: %+v", incomplete)
	}

	// 5. XSS / raw HTML / javascript: URLs are BOTH flagged as blocking issues AND stripped by goldmark + bluemonday.
	xssTrans := make(map[string]legal.LocaleContent, len(legal.SupportedLocales))
	for _, loc := range legal.SupportedLocales {
		xssTrans[loc] = legal.LocaleContent{
			Title:    "Terms v2 " + loc,
			Markdown: "# Terms\n\nContact {{support_email}} <script>alert(1)</script> [click](javascript:alert(2)) [safe](https://example.org)",
		}
	}
	updBody, _ := json.Marshal(map[string]any{
		"expected_revision": 1,
		"effective_date":    "2026-03-01",
		"translations":      xssTrans,
		"reason":            "fill all 8 locales with xss",
	})
	root.do("PUT", "admin/legal/documents/terms/versions/v2026-02", string(updBody), 200)
	xssPrev := decode[legal.LegalPreviewResult](t, root.do("POST", "admin/legal/documents/terms/versions/v2026-02/preview", "", 200))
	if xssPrev.ReadyToPublish || len(xssPrev.Issues) == 0 {
		t.Fatalf("expected XSS markdown to fail ReadyToPublish: %+v", xssPrev)
	}
	rendered := xssPrev.Translations["en-US"].HTML
	if strings.Contains(rendered, "<script") || strings.Contains(rendered, "javascript:") || !strings.Contains(rendered, "help@stuhelper.example") || !strings.Contains(rendered, "https://example.org") {
		t.Fatalf("unexpected sanitized HTML: %s", rendered)
	}

	// Clean Markdown with template variable and safe link becomes ReadyToPublish!
	cleanTrans := make(map[string]legal.LocaleContent, len(legal.SupportedLocales))
	for _, loc := range legal.SupportedLocales {
		cleanTrans[loc] = legal.LocaleContent{
			Title:    "Terms v2 " + loc,
			Markdown: "# Terms\n\nContact {{support_email}} [safe](https://example.org)",
		}
	}
	cleanBody, _ := json.Marshal(map[string]any{
		"expected_revision": 2,
		"effective_date":    "2026-03-01",
		"translations":      cleanTrans,
		"reason":            "clean markdown",
	})
	root.do("PUT", "admin/legal/documents/terms/versions/v2026-02", string(cleanBody), 200)
	prev := decode[legal.LegalPreviewResult](t, root.do("POST", "admin/legal/documents/terms/versions/v2026-02/preview", "", 200))
	if !prev.ReadyToPublish || prev.PublicationDigest == "" {
		t.Fatalf("expected ready preview: %+v", prev)
	}

	// 6. Publishing with wrong digest MUST return 409 conflict!
	root.do("POST", "admin/legal/documents/terms/versions/v2026-02/publish", `{"expected_revision":3,"publication_digest":"0000000000000000000000000000000000000000000000000000000000000000","reason":"drift"}`, 409)

	// Publish with exact digest succeeds; published version cannot be edited or deleted via API.
	pubBody, _ := json.Marshal(map[string]any{
		"expected_revision":  3,
		"publication_digest": prev.PublicationDigest,
		"reason":             "release v2026-02",
	})
	root.do("POST", "admin/legal/documents/terms/versions/v2026-02/publish", string(pubBody), 200)
	root.do("DELETE", "admin/legal/documents/terms/versions/v2026-02", `{"reason":"cannot delete published"}`, 409)

	// Mutating variable later does NOT alter already-published HTML!
	root.do("PUT", "admin/legal/variables/support_email", `{"expected_revision":1,"description":"Updated","value":"new@stuhelper.example","reason":"rotate"}`, 200)
	affected := decode[[]legal.AdminLegalDocument](t, root.do("GET", "admin/legal/documents", "", 200))
	if len(affected) == 0 || affected[0].Slug != "terms" || len(affected[0].Versions) != 2 || strings.Join(affected[0].Versions[0].ChangedVariables, ",") != "support_email" || len(affected[0].Versions[1].ChangedVariables) != 0 {
		t.Fatal("variable change did not identify only affected versions")
	}
	root.do("DELETE", "admin/legal/variables/support_email", `{"reason":"cleanup"}`, 204)
	detail := decode[legal.AdminLegalVersionDetail](t, root.do("GET", "admin/legal/documents/terms/versions/v2026-02", "", 200))
	if strings.Join(detail.ChangedVariables, ",") != "support_email" {
		t.Fatal("deleted variable missing from change list")
	}
	live := decode[legal.PublicLegalDocument](t, anon.do("GET", "legal/documents/terms?locale=en-US", "", 200))
	if live.Version != "v2026-02" || !strings.Contains(live.HTML, "help@stuhelper.example") || strings.Contains(live.HTML, "new@stuhelper.example") {
		t.Fatalf("published HTML drifted after variable edit: %+v", live)
	}

	// Archive previous version v2026-01 -> still readable in public version history!
	root.do("POST", "admin/legal/documents/terms/versions/v2026-01/archive", `{"expected_revision":1,"reason":"superseded"}`, 200)
	hist := decode[[]legal.PublicLegalVersionSummary](t, anon.do("GET", "legal/documents/terms/versions", "", 200))
	if len(hist) < 2 {
		t.Fatalf("expected 2 versions in public history, got %+v", hist)
	}
	archived := decode[legal.PublicLegalDocument](t, anon.do("GET", "legal/documents/terms/versions/v2026-01?locale=zh-CN", "", 200))
	if archived.Status != "archived" {
		t.Fatalf("expected archived status, got %+v", archived)
	}
}

func TestR1aReviewFAQReadingGateAndClosureConsentArchive(t *testing.T) {
	t.Parallel()
	// Short 1s read duration for fast deterministic testing.
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true, LegalMinReadSeconds: 1})
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	mPrincipal := member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses?campus=main&sort=code", "", 200))
	terms := decode[[]struct {
		ID string `json:"id"`
	}](t, member.do("GET", "schools/east/terms", "", 200))
	var teacherID string
	if err := owner.QueryRow(t.Context(), `SELECT teacher_id::text FROM core.course_teachers WHERE course_id=$1 LIMIT 1`, courses.Items[0].ID).Scan(&teacherID); err != nil {
		t.Fatal(err)
	}

	// Publish review-faq v1 -> activates mandatory reading gate!
	digest := publishLegalVersion(t, root, "review-faq", "v1", true)

	reviewBody := fmt.Sprintf(`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,"teacher_ids":[%q],"title":"Test","body":"Detailed course review","ratings":{"recommendation":4,"quality":4,"difficulty":3,"workload":3,"grading":4}}`, courses.Items[0].ID, terms[0].ID, teacherID)
	blocked := member.do("POST", "schools/east/reviews", reviewBody, 403)
	if decode[Problem](t, blocked).Code != "reading_required" || blocked.Header().Get("X-Reading-Slug") != "review-faq" {
		t.Fatalf("expected 403 reading_required with X-Reading-Slug=review-faq, got %s hdr=%v", blocked.Body.String(), blocked.Header())
	}

	// Start reading timer -> immediate confirm fails; scrolled_to_end=false fails.
	status := decode[legal.ReadingStatus](t, member.do("POST", "legal/reading/review-faq/start", "", 200))
	if status.Confirmed || status.AvailableAt == nil || status.Digest != digest {
		t.Fatalf("unexpected reading start: %+v", status)
	}
	confirmBody, _ := json.Marshal(map[string]any{"version": "v1", "digest": digest, "scrolled_to_end": true})
	member.do("PUT", "legal/reading/review-faq/confirm", string(confirmBody), 422)
	notScrolled, _ := json.Marshal(map[string]any{"version": "v1", "digest": digest, "scrolled_to_end": false})
	time.Sleep(1100 * time.Millisecond)
	member.do("PUT", "legal/reading/review-faq/confirm", string(notScrolled), 422)

	// Confirm after 1s + scrolled_to_end=true -> unlocks review submission!
	done := decode[legal.ReadingStatus](t, member.do("PUT", "legal/reading/review-faq/confirm", string(confirmBody), 200))
	if !done.Confirmed {
		t.Fatalf("expected confirmed reading status: %+v", done)
	}
	member.do("POST", "schools/east/reviews", reviewBody, 200)

	// Account closure archives consents into anonymized 3-year identity.legal_consent_archive & deletes active rows!
	member.do("POST", "profile/closure", "", 200)
	if _, err := owner.Exec(t.Context(), `UPDATE identity.users SET closure_effective_at=now()-interval '1 second' WHERE id=$1`, mPrincipal.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := api.FinalizeExpiredClosures(t.Context()); err != nil || n != 1 {
		t.Fatalf("finalize closure: n=%d err=%v", n, err)
	}
	var activeConsents, activeReads, archivedCount int
	sum := sha256.Sum256([]byte("stuhelper:consent-archive:v1:" + mPrincipal.ID))
	wantRef := hex.EncodeToString(sum[:])
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM identity.legal_consents WHERE user_id=$1`, mPrincipal.ID).Scan(&activeConsents); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM identity.legal_reading_confirmations WHERE user_id=$1`, mPrincipal.ID).Scan(&activeReads); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM identity.legal_consent_archive WHERE account_ref=$1 AND delete_after > now() + interval '2 years 11 months'`, wantRef).Scan(&archivedCount); err != nil {
		t.Fatal(err)
	}
	if activeConsents != 0 || activeReads != 0 || archivedCount != 2 {
		t.Fatalf("unexpected consent archive state: active=%d reads=%d archived=%d", activeConsents, activeReads, archivedCount)
	}
}
