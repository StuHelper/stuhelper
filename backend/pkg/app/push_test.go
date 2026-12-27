package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/jackc/pgx/v5"
)

type recordingPush struct{ sent atomic.Int32 }

func (*recordingPush) ProtectRegistration(token string) ([]byte, error) {
	digest := sha256.Sum256([]byte(token))
	return digest[:], nil
}
func (p *recordingPush) DispatchTx(_ context.Context, _ pgx.Tx, handle []byte, envelope PushEnvelope) error {
	data, err := json.Marshal(envelope)
	if err != nil {
		return err
	}
	var fields map[string]any
	if err = json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if len(handle) != 32 || len(fields) != 3 || fields["version"] != float64(1) || fields["eventType"] != "inbox_changed" || len(envelope.OpaqueEventID) != 32 || fields["opaqueEventId"] != envelope.OpaqueEventID {
		return fmt.Errorf("invalid delivery envelope")
	}
	p.sent.Add(1)
	return nil
}

func TestPushFamilyLifecycle(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	push := &recordingPush{}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true, Push: push})
	web := client{t: t, api: api}
	uid := web.login("member").ID
	f := reviewFixture{root: web, owner: owner}
	f.startNotifications()
	const path = "auth/sessions/current/push"
	const body = `{"registration_token":"synthetic-registration"}`
	login := func() auth.TokenPair {
		return decode[auth.TokenPair](t, web.do("POST", "auth/tokens", localDevice, 200))
	}
	pair := login()
	phone := mobileClient(t, api, pair)
	phone.do("PUT", path, body, 403)
	phone.do("POST", "auth/consents", defaultConsentsBody, 200)
	web.do("PUT", path, body, 403)
	phone.do("PUT", path, body, 204)
	sessions := phone.do("GET", "auth/sessions", "", 200)
	if strings.Contains(sessions.Body.String(), "registration") || strings.Contains(sessions.Body.String(), "family") {
		t.Fatal("binding exposed")
	}
	const registered = "SELECT count(*) FROM identity.sessions WHERE push_handle IS NOT NULL OR push_expires_at IS NOT NULL"
	f.count(1, registered)
	send := func(want int32) {
		t.Helper()
		err := pgx.BeginFunc(ctx, api.Pool(), func(tx pgx.Tx) error {
			return api.NotifyTx(ctx, tx, NotificationEvent{OwnerID: uid, TitleKey: "account.closure_cancelled", TargetKind: "account", SourceModule: "identity"})
		})
		if err != nil {
			t.Fatal(err)
		}
		f.drainNotifications()
		if got := push.sent.Load(); got != want {
			t.Fatalf("sent %d, want %d", got, want)
		}
	}
	send(1)
	refresh := fmt.Sprintf(`{"refresh_token":%q}`, pair.RefreshToken)
	next := decode[auth.TokenPair](t, web.do("POST", "auth/tokens/refresh", refresh, 200))
	f.count(1, registered)
	mobileClient(t, api, next).do("GET", "auth/session", "", 200)
	send(2)
	web.do("POST", "auth/tokens/refresh", refresh, 401)
	f.count(0, registered)
	send(2)
	pair = login()
	phone = mobileClient(t, api, pair)
	phone.do("PUT", path, body, 204)
	phone.do("DELETE", path, "", 204)
	send(2)
	phone.do("PUT", path, body, 204)
	web.do("POST", "auth/tokens/revoke", fmt.Sprintf(`{"access_token":%q}`, pair.AccessToken), 204)
	f.count(0, registered)
	send(2)
	phone = mobileClient(t, api, login())
	phone.do("PUT", path, body, 204)
	f.exec("UPDATE identity.sessions SET push_expires_at=now()-interval '1 minute' WHERE push_handle IS NOT NULL")
	send(2)
	phone.do("PUT", path, body, 204)
	second := mobileClient(t, api, login())
	second.do("PUT", path, body, 204)
	f.count(2, registered)
	web.do("POST", "profile/closure", "", 200)
	f.count(0, registered)
	web.do("DELETE", "profile/closure", "", 204)
	f.count(0, registered)
	send(2)
	phone.do("PUT", path, body, 204)
	f.exec("UPDATE identity.users SET status='closing',closure_requested_at=now()-interval '20 days',closure_effective_at=now()-interval '1 minute' WHERE id=$1", uid)
	if n, err := api.FinalizeExpiredClosures(ctx); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	f.count(0, registered)
	send(2)
}
