package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/danielgtaylor/huma/v2"
)

func TestRouteFitness(t *testing.T) {
	a, err := New().Build(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	fn := func(context.Context, *struct{}) (*struct{}, error) { return nil, nil }
	huma.Register(a.Huma(), op("GET", "/api/unchecked", "raw"), fn)
	if a.VerifyRoutes() == nil {
		t.Fatal("raw Huma Registration passed")
	}
	for _, p := range []RoutePolicy{{Auth: 0, Cache: CacheNoStore, Guard: None, Consent: Exempt}, {Auth: Public, Cache: 0, Guard: None, Consent: Exempt}, {Auth: Public, Cache: CacheNoStore, Guard: 0, Consent: Exempt}, {Auth: Public, Cache: CacheNoStore, Guard: None, Consent: 0}, {Auth: Public, Cache: CachePrivateETag, Guard: None, Consent: Exempt}} {
		b := NewAPI(Config{})
		Register(b, op("GET", "/api/incomplete", "bad"), p, fn)
		if b.VerifyRoutes() == nil {
			t.Fatal(p)
		}
	}
}

func TestPrimitives(t *testing.T) {
	codec := Codec[int]{Key: []byte(strings.Repeat("x", 32)), Scope: "one", MaxBytes: 8}
	token, err := codec.Encode(17)
	if err != nil {
		t.Fatal(err)
	}
	if v, e := codec.Decode(token); v != 17 || e != nil {
		t.Fatal(v, e)
	}
	codec.Scope = "two"
	for _, s := range []string{token, token + "\n", strings.Repeat("x", 150)} {
		if _, e := codec.Decode(s); e == nil {
			t.Fatal("cursor accepted")
		}
	}
	if !ValidKey("1234567~") || ValidKey("1234567 ") || ValidKey("short") || ValidKey(strings.Repeat("a", 129)) {
		t.Fatal("key")
	}
	r := NewRegistry()
	r.Freeze()
	defer func() {
		if recover() == nil {
			t.Fatal("unfrozen")
		}
	}()
	r.Add(BoolSpec("new", true, true))
}

func TestAdmin(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	t.Setenv("STUHELPER_STORAGE_ROOT", t.TempDir())
	c := Config{DatabaseURL: d.Owner, RuntimeRole: d.Role, Origins: "http://localhost", DevSeed: true, LocalAuth: true, CursorKey: strings.Repeat("x", 32)}
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	owner, err := Open(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if _, err = owner.Exec(ctx, PrintGrants(c)); err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	a, err := New().Build(c, pool)
	if err != nil {
		t.Fatal(err)
	}
	var cookies []*http.Cookie
	locale := "en-US"
	req := func(method, path, body, origin, key, tag string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept-Language", locale)
		r.Header.Set("Origin", origin)
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("If-None-Match", tag)
		for _, cookie := range cookies {
			r.AddCookie(cookie)
			if cookie.Name == "stuhelper_csrf" {
				r.Header.Set("X-CSRF-Token", cookie.Value)
			}
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %d: %s", path, w.Code, w.Body.String())
		}
		return w
	}
	const path = "admin/policies"
	req("GET", path, "", "", "", "", 401)
	const credentialsJSON = `{"username":"admin","password":"demo-admin"}`
	for _, bad := range []string{"", "https://other"} {
		req("POST", "auth/login", credentialsJSON, bad, "", "", 403)
	}
	req("POST", "auth/login", strings.Replace(credentialsJSON, "demo-admin", "wrong", 1), c.Origins, "", "", 401)
	login := req("POST", "auth/login", credentialsJSON, c.Origins, "", "", 204)
	cookies = login.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatal("cookies")
	}
	w := req("GET", path, "", "", "", "", 200)
	var id string
	if err = pool.QueryRow(ctx, "SELECT id::text FROM identity.users WHERE username='admin'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	tag := fmt.Sprintf(`"%x"`, sha256.Sum256([]byte("v1\x00"+id+"\x00\x00en-US\x00"+w.Body.String())))
	if w.Header().Get("ETag") != tag || w.Header().Get("Vary") != "Cookie, Accept-Language" {
		t.Fatal("unscoped", w.Header())
	}
	req("GET", path, "", "", "", tag, 304)
	for _, scope := range [][2]string{{"ar-EG", ""}, {"en-US", "west"}} {
		locale = scope[0]
		target := path
		if scope[1] != "" {
			target = path + "?school=" + scope[1]
		}
		other := req("GET", target, "", "", "", tag, 200)
		if other.Header().Get("ETag") == tag || other.Body.String() != w.Body.String() {
			t.Fatal("invalid private scope")
		}
	}
	locale = "en-US"
	const edit = path + "/account.closure_cooling_days"
	const body = `{"value":20,"expected_revision":0,"reason":"test"}`
	saved := cookies
	cookies = saved[:1]
	req("PUT", edit, body, c.Origins, "test-key", "", 403)
	cookies = saved
	req("PUT", edit, body, "https://other", "test-key", "", 403)
	req("PUT", edit, strings.Replace(body, "20", "99", 1), c.Origins, "test-key", "", 422)
	for range 2 {
		req("PUT", edit, body, c.Origins, "test-key", "", 200)
	}
	req("PUT", edit, body, c.Origins, "next-key", "", 409)
	req("PUT", edit, strings.Replace(body, "20", "21", 1), c.Origins, "test-key", "", 409)
	var count int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM platform.audit_logs").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	for i := 1; i <= 20; i++ {
		req("PUT", edit, fmt.Sprintf(`{"value":%d,"expected_revision":%d,"reason":"page"}`, i, i), c.Origins, fmt.Sprintf("cursor-%02d", i), "", 200)
	}
	page := func(cursor string) admin.Page {
		w := req("GET", "admin/audit-logs?cursor="+cursor, "", "", "", "", 200)
		var result admin.Page
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if _, err = owner.Exec(ctx, `UPDATE platform.audit_logs SET created_at=now()+interval '1 day' WHERE reason='page' AND after_value='20'::jsonb`); err != nil {
		t.Fatal(err)
	}
	first := page("")
	if len(first.Items) == 0 || first.Items[0].After != float64(20) {
		t.Fatal("newest entry lost to clock skew")
	}
	if len(first.Items) != 20 || first.Cursor == "" {
		t.Fatal("first page")
	}
	last := page(first.Cursor)
	if len(last.Items) != 1 || last.Cursor != "" || last.Items[0].Reason != "test" {
		t.Fatal("last page")
	}
	req("GET", "admin/audit-logs?cursor=fake", "", "", "", "", 422)

	pool.Close()
	for _, w := range []*httptest.ResponseRecorder{
		req("GET", path, "", "", "", "", 503), req("POST", "auth/login", credentialsJSON, c.Origins, "", "", 503),
	} {
		if !strings.Contains(w.Body.String(), `"code":"internal"`) || strings.Contains(w.Body.String(), "closed") {
			t.Fatal(w.Body.String())
		}
	}
}

func TestLoginThrottlingIsPeerScoped(t *testing.T) {
	api, _ := testAPI(t, Config{LocalAuth: true, DevSeed: true})
	login := func(peer, password string) int {
		req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(fmt.Sprintf(`{"username":"member","password":%q}`, password)))
		req.RemoteAddr = peer
		req.Header.Set("Origin", localOrigin)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		return w.Code
	}
	for i := range 20 {
		status := login("192.0.2.1:1234", "wrong")
		if status == 429 && i >= 12 {
			if got := login("192.0.2.2:5678", "demo-member"); got != 204 {
				t.Fatalf("victim login: %d", got)
			}
			return
		}
		if status != 401 {
			t.Fatal(i, status)
		}
	}
	t.Fatal("attacker never throttled")
}
