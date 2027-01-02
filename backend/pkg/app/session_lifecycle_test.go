package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
)

type testReviewer struct {
	calls            atomic.Int32
	entered, release chan struct{}
	ended            chan struct{}
}

func (p *testReviewer) Review(ctx context.Context, g sqlc.ClaimRecheckRow) error {
	if p.calls.Add(1) == 1 {
		close(p.entered)
	}
	select {
	case <-p.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	return errors.New("test outage")
}
func (p *testReviewer) EndSession(ctx context.Context, h sqlc.LogoutHintRow) {
	close(p.ended)
	<-ctx.Done()
}

func TestGrantLifetimeAndConcurrentReview(t *testing.T) {
	ctx := t.Context()
	a, db := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	c := client{t: t, api: a}
	c.cookies = c.do("POST", "auth/login", `{"username":"member","password":"demo-member"}`, 204).Result().Cookies()
	for _, cookie := range c.cookies {
		if cookie.MaxAge < 7775998 || cookie.MaxAge > 7776000 || cookie.HttpOnly != (cookie.Name == "stuhelper_session") {
			t.Fatal(cookie.Name, cookie.MaxAge, cookie.HttpOnly)
		}
	}
	exec := func(s string) {
		t.Helper()
		if _, e := db.Exec(ctx, s); e != nil {
			t.Fatal(e)
		}
	}
	check := func(s string) {
		t.Helper()
		var ok bool
		if e := db.QueryRow(ctx, "SELECT "+s+" FROM identity.session_grants").Scan(&ok); e != nil || !ok {
			t.Fatal(s, e)
		}
	}
	check("idle_until-created_at=interval '720 hours' AND absolute_until-created_at=interval '2160 hours' AND phone_auth_at IS NULL")
	exec("UPDATE identity.session_grants SET last_active_at=now()-interval '5 hours'")
	c.do("GET", "auth/session", "", 200)
	check("last_active_at<now()-interval '4 hours'")
	exec("UPDATE identity.session_grants SET last_active_at=now()-interval '6 hours',idle_until=now()+interval '1 day'")
	c.do("GET", "auth/session", "", 200)
	check("idle_until>now()+interval '719 hours'")
	p := &testReviewer{entered: make(chan struct{}), release: make(chan struct{}), ended: make(chan struct{})}
	a.SetSessionProvider(p)
	exec("UPDATE identity.session_grants SET issuer='',subject='synthetic',upstream_confirmed_at=now()-interval '6 hours',upstream_tokens_enc='sealed'")
	responses := make(chan int, 25)
	for range 25 {
		go func() {
			r := httptest.NewRequest("GET", "/api/v1/auth/session", nil)
			for _, cookie := range c.cookies {
				r.AddCookie(cookie)
			}
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			responses <- w.Code
		}()
	}
	select {
	case <-p.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("no leader")
	}
	for range 24 {
		select {
		case status := <-responses:
			if status != 200 {
				t.Fatal(status)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("follower waited for leader")
		}
	}
	close(p.release)
	if status := <-responses; status != http.StatusOK || p.calls.Load() != 1 {
		t.Fatal(status, p.calls.Load())
	}
	exec("UPDATE identity.session_grants SET upstream_confirmed_at=now()-interval '7 hours'")
	c.do("GET", "auth/session", "", 503)
	start := time.Now()
	c.do("POST", "auth/logout", "", 204)
	if elapsed := time.Since(start); elapsed < 240*time.Millisecond || elapsed > 750*time.Millisecond {
		t.Fatal(elapsed)
	}
	check("revoked_at IS NOT NULL AND upstream_tokens_enc IS NULL")
	c.do("GET", "auth/session", "", 401)
	timing := appcore.Config{}.SessionTiming()
	timing.Idle = 2 * time.Second
	if (appcore.Config{Timing: &timing}).SessionTiming().Renew != time.Second {
		t.Fatal("idle/2 cap")
	}
}

func TestBearerGrantRotationAndIdle(t *testing.T) {
	a, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	c := client{t: t, api: a}
	pair := decode[auth.TokenPair](t, c.do("POST", "auth/tokens", localDevice, 200))
	exec := func(query string) {
		t.Helper()
		if _, e := owner.Exec(t.Context(), query); e != nil {
			t.Fatal(e)
		}
	}
	exec(`UPDATE identity.session_grants SET issuer='https://synthetic.example',subject='member',upstream_tokens_enc='sealed',
 upstream_confirmed_at=now(),phone_auth_at=created_at-interval '30 minutes'`)
	next := decode[auth.TokenPair](t, c.do("POST", "auth/tokens/refresh", fmt.Sprintf(`{"refresh_token":%q}`, pair.RefreshToken), 200))
	var valid bool
	err := owner.QueryRow(t.Context(), `SELECT count(*)=2 AND count(DISTINCT grant_id)=1 AND bool_and(g.phone_auth_at=g.created_at-interval '30 minutes')
 FROM identity.sessions s JOIN identity.session_grants g USING(grant_id)`).Scan(&valid)
	if err != nil || !valid {
		t.Fatal("rotation changed grant or proof", err)
	}
	exec("UPDATE identity.session_grants SET idle_until=now()-interval '1 second'")
	mobileClient(t, a, next).do("GET", "auth/session", "", 401)
	c.do("POST", "auth/tokens/refresh", fmt.Sprintf(`{"refresh_token":%q}`, next.RefreshToken), 401)
}

func TestConfirmRecheckRespectsProviderFence(t *testing.T) {
	a, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	c := client{t: t, api: a}
	c.cookies = c.do("POST", "auth/login", `{"username":"member","password":"demo-member"}`, 204).Result().Cookies()
	ctx := t.Context()
	if _, err := owner.Exec(ctx, `UPDATE identity.session_grants SET issuer='https://id.example',subject='fenced',upstream_confirmed_at=now()-interval '7 hours',upstream_tokens_enc='sealed'`); err != nil {
		t.Fatal(err)
	}
	q := sqlc.New(owner)
	var gid string
	var confirmed sqlc.ClaimRecheckParams
	if err := owner.QueryRow(ctx, `SELECT grant_id::text,upstream_confirmed_at FROM identity.session_grants`).Scan(&gid, &confirmed.UpstreamConfirmedAt); err != nil {
		t.Fatal(err)
	}
	confirmed.Gid = gid
	claim, err := q.ClaimRecheck(ctx, confirmed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `INSERT INTO identity.provider_fences(issuer,subject,event_time,event_name,revoke_through,expires_at)
 VALUES('https://id.example','fenced',now(),'evt1',now()+interval '5 seconds',now()+interval '30 seconds')`); err != nil {
		t.Fatal(err)
	}
	n, err := q.ConfirmRecheck(ctx, sqlc.ConfirmRecheckParams{GrantID: claim.GrantID, RecheckLeaseOwner: claim.RecheckLeaseOwner, UpstreamConfirmedAt: claim.Started, UpstreamTokensEnc: []byte("next")})
	if err != nil || n != 0 {
		t.Fatalf("expected fence to block recheck confirmation, got n=%d err=%v", n, err)
	}
}
