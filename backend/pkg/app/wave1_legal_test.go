package app

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/legal"
	"github.com/jackc/pgx/v5"
)

func TestWave1EffectiveLegalSet(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	if err := New().VerifyCatalogGrants(ctx, api.Pool(), api.Config().RuntimeRole); err != nil {
		t.Fatal(err)
	}
	admin, member := client{t: t, api: api}, client{t: t, api: api}
	admin.login("admin")
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	// The test database and caller may use any timezone. Only the Beijing calendar counts.
	if _, err := owner.Exec(ctx, `INSERT INTO platform.legal_document_versions(slug,version,status,effective_date,translations,publication_digest,variable_snapshot,published_at)
        SELECT slug, CASE WHEN n=0 THEN 'today' ELSE 'future' END, 'published',
          (now() AT TIME ZONE 'Asia/Shanghai')::date+n, translations, repeat('a',64),'{}',now()
        FROM platform.legal_document_versions CROSS JOIN generate_series(0,1) n WHERE slug='terms' AND version='v2026-01'`); err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, api.Pool(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL TIME ZONE 'Pacific/Honolulu'"); err != nil {
			return err
		}
		v, err := ResolveLegalVersion(ctx, tx, "terms")
		if err == nil && (v.Version != "today" || v.Digest != strings.Repeat("a", 64)) {
			return fmt.Errorf("wrong effective version %v", v)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const path = "legal/documents/terms"
	if d := decode[legal.PublicLegalDocument](t, member.do("GET", path, "", 200)); d.Version != "today" {
		t.Fatal(d)
	}
	member.do("GET", path+"/versions/future", "", 200)
	if terms := decode[appcore.Terms](t, member.do("GET", "auth/consents", "", 200)); terms.Version != "today" || terms.Accepted {
		t.Fatal(terms)
	}
	member.do("POST", "auth/consents", `{"version":"future"}`, 409)
	member.do("POST", "auth/consents", `{"version":"today"}`, 200)
	member.do("GET", "profile/me", "", 200)
	// Competing archives must not both count the other version as a fallback.
	archive := func(version string) <-chan int {
		return requestStatus(admin, "POST", "admin/legal/documents/terms/versions/"+version+"/archive", rev1)
	}
	a, b := archive("today"), archive("v2026-01")
	if x, y := <-a, <-b; min(x, y) != 200 || max(x, y) != 409 {
		t.Fatal(x, y)
	}
	if _, err := owner.Exec(ctx, `UPDATE platform.legal_document_versions SET status='archived',revision=revision+1,updated_at=now() WHERE slug='terms' AND status='published' AND version<>'future'`); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"auth/session", "auth/consents", "profile/me", "legal/documents/terms", "legal/documents/terms/html"} {
		if w := member.do("GET", path, "", 503); w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cached unavailable response", path)
		}
	}
	member.do("POST", "auth/consents", defaultConsentsBody, 503)
	member.do("GET", "profile/closure", "", 200)
	member.do("POST", "profile/closure", "", 200)
	member.do("DELETE", "profile/closure", "", 204)
	// Administrators can repair the missing publication.
	publishLegalVersion(t, admin, "terms", "repair", false)
	member.do("GET", "auth/consents", "", 200)
}

func TestWave1RereadMilestone(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	admin, member := client{t: t, api: api}, client{t: t, api: api}
	admin.login("admin")
	uid := member.login("member").ID
	const slug = "review-faq"
	confirm := func(version, digest string) {
		t.Helper()
		member.do("POST", "legal/reading/"+slug+"/start", "", 200)
		if _, err := owner.Exec(ctx, `UPDATE identity.legal_reading_attempts SET started_at=now()-interval '1 minute' WHERE user_id=$1`, uid); err != nil {
			t.Fatal(err)
		}
		member.do("PUT", "legal/reading/"+slug+"/confirm", fmt.Sprintf(`{"version":%q,"digest":%q,"scrolled_to_end":true}`, version, digest), 200)
	}
	confirm("one", publishLegalVersion(t, admin, slug, "one", false))
	publishLegalVersion(t, admin, slug, "two", true)
	digest := publishLegalVersion(t, admin, slug, "three", false)
	check := func(confirmed bool) {
		t.Helper()
		st := decode[legal.ReadingStatus](t, member.do("GET", "legal/reading/"+slug, "", 200))
		if st.Confirmed != confirmed || st.RereadVersion != "two" || !st.RequireReread {
			t.Fatalf("unexpected status %+v", st)
		}
		p := appcore.CheckReadingRequired(ctx, api.Queries(), uid, slug)
		if confirmed && p != nil || !confirmed && (p == nil || p.Code != "reading_required") {
			t.Fatalf("write gate disagreed: %+v", p)
		}
	}
	check(false)
	admin.do("POST", "admin/legal/documents/review-faq/versions/two/archive", `{"expected_revision":2}`, 200)
	check(false)
	confirm("three", digest)
	publishLegalVersion(t, admin, slug, "four", false)
	check(true)
	if _, err := owner.Exec(ctx, `INSERT INTO platform.legal_document_versions(slug,version,status,require_reread,effective_date,translations,publication_digest,variable_snapshot,published_at)
        SELECT slug,'future','published',true,(now() AT TIME ZONE 'Asia/Shanghai')::date+1,translations,repeat('a',64),'{}',now()
        FROM platform.legal_document_versions WHERE slug='review-faq' AND version='four'`); err != nil {
		t.Fatal(err)
	}
	check(true)
}

func TestWave1HTMLOriginAndLocale(t *testing.T) {
	const origin = "https://sign-in.example.org"
	t.Setenv("STUHELPER_SSO_ORIGIN", origin)
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true, SSOOrigin: appcore.Env().SSOOrigin})
	root := client{t: t, api: api}
	root.login("admin")
	for _, slug := range []string{"sso-terms", "sso-privacy", "terms"} {
		if slug != "terms" {
			publishLegalVersion(t, root, slug, "approved", false)
		}
		path := "legal/documents/" + slug
		anon := client{t: t, api: api, headers: map[string]string{"Origin": origin, "Accept-Language": "fr-FR, en;q=0.5"}}
		for _, tc := range []struct{ query, want string }{{"", "fr-FR"}, {"?locale=ar-EG", "ar-EG"}, {"?locale=de-DE", "zh-CN"}} {
			d := decode[legal.PublicLegalDocument](t, anon.do("GET", path+tc.query, "", 200))
			w := anon.do("GET", path+"/html"+tc.query, "", 200)
			h := w.Header()
			if d.HTML == "" || w.Body.String() != d.HTML || h.Get("Content-Language") != tc.want || d.Locale != tc.want || h.Get("Content-Type") != "text/html; charset=utf-8" ||
				h.Get("Cache-Control") != "no-store" || h.Get("ETag") != "" || len(h.Values("Access-Control-Allow-Origin")) != 1 || h.Get("Access-Control-Allow-Origin") != origin || !strings.Contains(h.Get("Vary"), "Origin") {
				t.Fatalf("%s headers %v body %s", slug, h, w.Body)
			}
		}
		for _, origins := range [][]string{nil, {origin + ".invalid"}, {origin, origin}, {"null"}} {
			req := httptest.NewRequest("GET", "/api/v1/"+path+"/html", nil)
			for _, v := range origins {
				req.Header.Add("Origin", v)
			}
			w := httptest.NewRecorder()
			api.ServeHTTP(w, req)
			if w.Code != 200 || len(w.Header().Values("Access-Control-Allow-Origin")) != 0 {
				t.Fatalf("unexpected CORS for %v: %v", origins, w.Header())
			}
		}
	}
	for _, bad := range []string{"*", origin + ",https://other.example.org", origin + "/path"} {
		if _, err := New().Build(Config{SSOOrigin: bad}, nil); err == nil {
			t.Fatalf("accepted invalid origin %s", bad)
		}
	}
}
