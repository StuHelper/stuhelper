package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWave1RestrictedSession(t *testing.T) {
	t.Parallel()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	member, anon := client{t: t, api: api}, client{t: t, api: api}
	u := member.login("member")
	if !u.ConsentRequired {
		t.Fatal("expected pending consent")
	}
	const appeals = "profile/appeals"
	const body = `{"subject":"Can you review?","body":"My explanation"}`
	anon.do("POST", appeals, body, 401)
	anon.do("GET", "profile/closure", "", 401)
	member.do("GET", "profile/me", "", 403)
	member.do("POST", "feedback/tickets", `{"category":"general","subject":"normal","body":"test"}`, 403)
	member.do("GET", "me/feedback/tickets", "", 403)
	member.do("POST", appeals, `{"category":"general","subject":"normal","body":"test"}`, 422)
	member.do("POST", "profile/closure", "", 200)
	if w := member.do("GET", "profile/closure", "", 200); !strings.Contains(w.Body.String(), "closure_effective_at") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Body)
	}
	bad := member
	bad.headers = map[string]string{"Origin": "https://other.example.org"}
	bad.do("POST", appeals, body, 403)
	bad.do("DELETE", "profile/closure", "", 403)
	type receipt struct {
		ID     string `json:"id"`
		Ticket string `json:"ticket_no"`
	}
	member.headers = map[string]string{"Idempotency-Key": "repeat-appeal"}
	r := decode[receipt](t, member.do("POST", appeals, body, 200))
	if r.ID == "" || r.Ticket == "" || decode[receipt](t, member.do("POST", appeals, body, 200)) != r {
		t.Fatal("invalid appeal receipt")
	}
	member.headers = nil
	path := appeals + "/" + r.ID
	member.do("POST", path+"/messages", `{"body":"additional evidence"}`, 200)
	w := member.do("GET", path, "", 200)
	if !strings.Contains(w.Body.String(), "additional evidence") || !strings.Contains(w.Body.String(), r.Ticket) || strings.Contains(w.Body.String(), u.ID) {
		t.Fatal(w.Body)
	}
	root := client{t: t, api: api}
	root.login("admin")
	root.do("GET", path, "", 404)
	root.do("POST", path+"/messages", `{"body":"not mine"}`, 404)
	member.do("DELETE", "profile/closure", "", 204)
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	ordinary := decode[receipt](t, member.do("POST", "feedback/tickets", `{"category":"general","subject":"normal","body":"test"}`, 200))
	publishLegalVersion(t, root, "terms", "v2", false)
	member.do("GET", appeals+"/"+ordinary.ID, "", 404)
	member.do("POST", appeals+"/"+ordinary.ID+"/messages", `{"body":"text"}`, 404)
	if _, err := owner.Exec(t.Context(), `UPDATE platform.feedback_tickets SET state='spam' WHERE id=$1`, r.ID); err != nil {
		t.Fatal(err)
	}
	member.do("POST", path+"/messages", `{"body":"text"}`, 409)
}

type closureBlock struct {
	name               string
	precheck, cleanup  bool
	checked, finalized int
}

func (e *closureBlock) Capability() string { return e.name }
func (*closureBlock) Register(*API)        {}
func (e *closureBlock) ClosurePrecheck(context.Context, Tx, string) error {
	e.checked++
	if e.precheck {
		return ClosureBlocked("pending_operations")
	}
	return nil
}
func (e *closureBlock) CloseAccount(context.Context, Tx, string) error {
	if e.cleanup {
		return NewError(409, "conflict", "sensitive detail must not persist")
	}
	return nil
}
func (e *closureBlock) AfterClosure(context.Context, *pgxpool.Pool, string) error {
	e.finalized++
	return nil
}

func TestWave1ClosureBlockedAndRetried(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	first, last := &closureBlock{name: "first"}, &closureBlock{name: "last", precheck: true}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, first, last)
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	uid := member.login("member").ID
	other, _ := addLocalUser(t, owner, api, "operator", "Operator")
	root.grant("operator", root.createRole("manager_wave", "users.manage"), "")
	member.do("POST", "profile/closure", "", 409)
	if first.checked != 1 || last.checked != 1 {
		t.Fatal("precheck chain incomplete")
	}
	if !strings.Contains(member.do("GET", "profile/closure", "", 200).Body.String(), `"active"`) {
		t.Fatal("precheck mutated account")
	}
	last.precheck = false
	expire := func() {
		t.Helper()
		member.do("POST", "profile/closure", "", 200)
		if _, err := owner.Exec(ctx, `UPDATE identity.users SET closure_effective_at=now()-interval '1 second' WHERE id=$1`, uid); err != nil {
			t.Fatal(err)
		}
		member.do("GET", "auth/session", "", 401)
	}
	const reason = `{"reason":"account review"}`
	base := "admin/closures/" + uid
	expire()
	root.do("POST", base+"/cancel", reason, 409)
	root.do("POST", base+"/retry", reason, 409)
	last.cleanup = true
	blocked := func(want string) {
		t.Helper()
		if n, err := api.FinalizeExpiredClosures(ctx); err == nil || n != 0 || last.finalized != 0 {
			t.Fatalf("closure n=%d err=%v", n, err)
		}
		page := decode[identity.AdminClosurePage](t, root.do("GET", "admin/closures?actionable=true", "", 200))
		if len(page.Items) != 1 || page.Items[0].ID != uid || page.Items[0].ClosureBlockedReason != want || page.Items[0].ClosureBlockedAt == nil || !page.Items[0].Actionable {
			t.Fatalf("unexpected blockers %+v", page)
		}
		var ok bool
		err := owner.QueryRow(ctx, `SELECT u.status='closing' AND u.username='member' AND EXISTS(SELECT FROM identity.user_identities i WHERE i.user_id=u.id)
             AND EXISTS(SELECT FROM identity.sessions s WHERE s.user_id=u.id AND revoked_at IS NULL)
             AND NOT EXISTS(SELECT FROM platform.audit_logs WHERE target_id=$1::text AND action='account.closure.finalized')
             FROM identity.users u WHERE id=$1::text::uuid`, uid).Scan(&ok)
		if err != nil || !ok {
			t.Fatal("partial cleanup escaped savepoint", err)
		}
	}
	blocked("last.cleanup")
	other.do("POST", base+"/cancel", reason, 403)
	other.do("POST", base+"/retry", reason, 403)
	root.do("POST", base+"/retry", reason, 409)
	root.do("POST", base+"/cancel", reason, 204)
	member.do("GET", "auth/session", "", 200)
	last.cleanup = false
	expire()
	last.precheck = true
	blocked("last.precheck.pending_operations")
	last.precheck = false
	root.do("POST", base+"/retry", reason, 204)
	root.do("POST", base+"/retry", reason, 409)
	if first.finalized != 1 || last.finalized != 1 {
		t.Fatal("post-commit callbacks ran incorrectly")
	}
	var ok bool
	if err := owner.QueryRow(ctx, `SELECT status='disabled' AND closure_blocked_reason='' AND closure_blocked_at IS NULL
      AND (SELECT count(*) FROM platform.audit_logs WHERE action='account.closure.blocked' AND target_id=$1::text)=2
      AND (SELECT count(*) FROM platform.audit_logs WHERE action='account.closure.admin_retry' AND target_id=$1::text)=2
      FROM identity.users WHERE id=$1::text::uuid`, uid).Scan(&ok); err != nil || !ok {
		t.Fatal("incorrect audit or final state", err)
	}
}

func TestWave1ClosureRiverBlocked(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	api := f.root.api
	replacement, replacementID := addLocalUser(t, f.owner, api, "replacement", "Replacement")
	// Both retiring admins are past the deadline and neither can serve as the other's successor.
	f.exec(`INSERT INTO platform.role_bindings(user_id,role_id)
		SELECT u.id,r.id FROM identity.users u,platform.roles r WHERE u.username='member' AND r.code='super_admin';
		UPDATE identity.users SET status='closing',closure_requested_at=now()-interval '1 day',
			closure_effective_at=now()-interval '1 second' WHERE username IN ('member','admin')`)
	const kind = "finalize_account_closures"
	job, err := api.River().Insert(ctx, cleanupJob{kind}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.startNotifications()
	for {
		var state string
		var attempt, failures int
		if err := f.owner.QueryRow(ctx, `SELECT state,attempt,coalesce(cardinality(errors),0)
			FROM platform.river_job WHERE id=$1`, job.Job.ID).Scan(&state, &attempt, &failures); err != nil {
			t.Fatal(err)
		}
		if failures != 0 || attempt > 1 || state == "discarded" {
			t.Fatalf("unexpected closure retry: state=%s attempt=%d failures=%d", state, attempt, failures)
		}
		if state == "completed" && attempt == 1 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err(), state, attempt)
		case <-time.After(25 * time.Millisecond):
		}
	}
	f.count(2, `SELECT count(*) FROM identity.users WHERE status='closing' AND closure_blocked_at IS NOT NULL
		AND closure_blocked_reason='account.last_admin'`)
	if ids, err := api.Queries().ExpiredClosures(ctx, "00000000-0000-0000-0000-000000000000"); err != nil || len(ids) != 0 {
		t.Fatalf("blocked accounts rescanned: %v %v", ids, err)
	}
	f.exec(`INSERT INTO platform.role_bindings(user_id,role_id) SELECT $1,id FROM platform.roles WHERE code='super_admin'`, replacementID)
	for username, action := range map[string]string{"member": "cancel", "admin": "retry"} {
		var uid string
		if err := f.owner.QueryRow(ctx, "SELECT id::text FROM identity.users WHERE username=$1", username).Scan(&uid); err != nil {
			t.Fatal(err)
		}
		replacement.do("POST", "admin/closures/"+uid+"/"+action, `{"reason":"replacement appointed"}`, 204)
	}
	f.count(1, "SELECT count(*) FROM identity.users WHERE status='active' AND username='member' AND closure_blocked_at IS NULL")
	f.count(1, "SELECT count(*) FROM identity.users WHERE status='disabled' AND closure_blocked_at IS NULL")
	f.count(2, "SELECT count(*) FROM platform.audit_logs WHERE action='account.closure.blocked'")
}

func TestWave1OIDCReviewAndProfileConflict(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	issuer := provider(t)
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true, OIDCIssuer: issuer, OIDCClientID: "client", OIDCClientSecret: "test-only", OIDCRedirectURL: redirectURL})
	root, c := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("PUT", "admin/profile-screening", `{"expected_revision":1,"nickname_enabled":true,"nickname_rule":"refer","avatar_enabled":true,"avatar_rule":"refer"}`, 200)
	start := c.do("GET", "auth/oidc/login", "", 302)
	c.cookies = start.Result().Cookies()
	browser := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := browser.Get(start.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	finish := c.do("GET", strings.TrimPrefix(res.Header.Get("Location"), localOrigin+"/api/v1/"), "", 302)
	c.cookies = finish.Result().Cookies()
	uid := decode[Principal](t, c.do("GET", "auth/session", "", 200)).ID
	c.do("POST", "auth/consents", defaultConsentsBody, 200)
	p := decode[identity.Profile](t, c.do("GET", "profile/me", "", 200))
	if p.DisplayName == "Alice Student" || p.PendingDisplayName != "Alice Student" || p.DisplayNameReviewState != "pending" || p.AvatarURL != "" {
		t.Fatalf("unreviewed claims %+v", p)
	}
	var task string
	if err := owner.QueryRow(ctx, `SELECT id::text FROM platform.moderation_tasks WHERE module='profiles' AND target_id=$1 AND content_kind='profile_nickname' AND state='waiting'`, uid).Scan(&task); err != nil {
		t.Fatal(err)
	}
	root.do("POST", decisionPath(task), `{"expected_revision":1,"action":"approve"}`, 200)
	c.do("PATCH", "profile/me", `{"bio":"missing"}`, 422)
	c.do("PATCH", "profile/me", fmt.Sprintf(`{"expected_revision":%d,"display_name":"stale"}`, p.ProfileRevision), 409)
	p = decode[identity.Profile](t, c.do("GET", "profile/me", "", 200))
	if p.DisplayName != "Alice Student" || p.PendingDisplayName != "" {
		t.Fatal(p)
	}
	name := "External candidate"
	apply := func() error {
		return pgx.BeginFunc(ctx, api.Pool(), func(tx pgx.Tx) error {
			_, err := ApplyProfileCandidate(ctx, tx, uid, ProfileCandidate{ExpectedRevision: p.ProfileRevision, DisplayName: &name})
			return err
		})
	}
	if err := apply(); err != nil {
		t.Fatal(err)
	}
	var prob *Problem
	if err := apply(); !errors.As(err, &prob) || prob.Status != 409 {
		t.Fatal("stale offer accepted", err)
	}
	p = decode[identity.Profile](t, c.do("GET", "profile/me", "", 200))
	if p.PendingDisplayName != name || p.DisplayName == name {
		t.Fatal(p)
	}
	patch := func(bio string) <-chan int {
		return requestStatus(c, "PATCH", "profile/me", fmt.Sprintf(`{"expected_revision":%d,"bio":%q}`, p.ProfileRevision, bio))
	}
	a, b := patch("first"), patch("second")
	if x, y := <-a, <-b; min(x, y) != 200 || max(x, y) != 409 {
		t.Fatal(x, y)
	}
}

func checkAvatarStaging(t *testing.T, api *API) {
	t.Helper()
	files, err := os.ReadDir(filepath.Join(api.Config().StorageRoot, "staging"))
	if err != nil && !errors.Is(err, os.ErrNotExist) || len(files) != 0 {
		t.Fatal("avatar staging cleanup", files, err)
	}
}

func TestWave1StoreProfileAvatar(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	uid := member.login("member").ID
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	root.do("PUT", "admin/profile-screening", `{"expected_revision":1,"nickname_enabled":true,"nickname_rule":"pass","avatar_enabled":true,"avatar_rule":"refer"}`, 200)

	data := tinyPNG(t)
	id, err := StoreProfileAvatar(ctx, api, uid, "avatar.png", data)
	if err != nil || id == "" {
		t.Fatal("store avatar", id, err)
	}
	checkAvatarStaging(t, api)
	var valid bool
	err = owner.QueryRow(ctx, `SELECT owner_id=$2 AND purpose='profile_avatar' AND state='staging'
		AND filename='avatar.png' AND mime_type='image/png' AND size_bytes=$3 AND sha256=$4
		FROM core.media_assets WHERE id=$1`, id, uid, len(data), fmt.Sprintf("%x", sha256.Sum256(data))).Scan(&valid)
	if err != nil || !valid {
		t.Fatal("invalid staged avatar", err)
	}
	profile := func() identity.Profile {
		return decode[identity.Profile](t, member.do("GET", "profile/me", "", 200))
	}
	before := profile()
	err = pgx.BeginFunc(ctx, api.Pool(), func(tx pgx.Tx) error {
		_, err := ApplyProfileCandidate(ctx, tx, uid, ProfileCandidate{ExpectedRevision: before.ProfileRevision, AvatarAssetID: &id})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if p := profile(); p.PendingAvatarAssetID != id || p.AvatarReviewState != "pending" || p.AvatarAssetID != "" {
		t.Fatalf("unexpected pending avatar: %+v", p)
	}
	anon := client{t: t, api: api}
	anon.do("GET", "users/member/avatar", "", 404)
	tasks := decode[appcore.TaskPage](t, root.do("GET", "admin/moderation/tasks?state=waiting&module=profiles", "", 200))
	if len(tasks.Items) != 1 || tasks.Items[0].ContentKind != "profile_avatar" || tasks.Items[0].TargetID != uid {
		t.Fatalf("unexpected avatar queue: %+v", tasks.Items)
	}
	root.do("POST", decisionPath(tasks.Items[0].ID), `{"expected_revision":1,"action":"approve"}`, 200)
	if p := profile(); p.AvatarAssetID != id || p.PendingAvatarAssetID != "" || p.AvatarReviewState != "" {
		t.Fatalf("unexpected approved avatar: %+v", p)
	}
	if !bytes.Equal(anon.do("GET", "users/member/avatar", "", 200).Body.Bytes(), data) {
		t.Fatal("published avatar differs from stored bytes")
	}
}

func TestWave1StoreProfileAvatarInvalid(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	member := client{t: t, api: api}
	uid := member.login("member").ID
	for _, tc := range []struct {
		user, filename string
		data           []byte
		status         int
	}{
		{"", "avatar.png", tinyPNG(t), 422},
		{"invalid-uuid", "avatar.png", tinyPNG(t), 422},
		{uid, "../avatar.png", tinyPNG(t), 422},
		{uid, "avatar.png", nil, 422},
		{uid, "avatar.png", []byte("<html>not an image</html>"), 415},
		{uid, "avatar.png", []byte("<svg/>"), 415},
		{uid, "avatar.png", make([]byte, attachment.ProfileAvatarMax+1), 413},
	} {
		id, err := StoreProfileAvatar(ctx, api, tc.user, tc.filename, tc.data)
		var problem *Problem
		if id != "" || !errors.As(err, &problem) || problem.Status != tc.status {
			t.Fatalf("%s (%d bytes): id=%q err=%v, want %d", tc.filename, len(tc.data), id, err, tc.status)
		}
	}
	var count int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM core.media_assets WHERE purpose='profile_avatar'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("invalid avatar persisted", count, err)
	}
	checkAvatarStaging(t, api)
}

func TestWave1StoreProfileAvatarRollback(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	uid := member.login("member").ID
	data := tinyPNG(t)
	store := func() string {
		t.Helper()
		id, err := StoreProfileAvatar(ctx, api, uid, "avatar.png", data)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := store(), store()
	if first == second {
		t.Fatal("duplicate bytes must produce independent assets")
	}
	apply := func(id string, result error) error {
		return pgx.BeginFunc(ctx, api.Pool(), func(tx pgx.Tx) error {
			if _, err := ApplyProfileCandidate(ctx, tx, uid, ProfileCandidate{ExpectedRevision: 1, AvatarAssetID: &id}); err != nil {
				return err
			}
			return result
		})
	}
	root.do("PUT", "admin/profile-screening", `{"expected_revision":1,"nickname_enabled":true,"nickname_rule":"pass","avatar_enabled":true,"avatar_rule":"reject"}`, 200)
	var problem *Problem
	if err := apply(first, nil); !errors.As(err, &problem) || problem.Status != 422 {
		t.Fatal("avatar rejection", err)
	}
	root.do("PUT", "admin/profile-screening", `{"expected_revision":2,"nickname_enabled":true,"nickname_rule":"pass","avatar_enabled":true,"avatar_rule":"pass"}`, 200)
	rollback := errors.New("rollback")
	if err := apply(first, rollback); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if err := apply(second, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE core.media_assets SET created_at=now()-interval '25 hours' WHERE id=$1`, first); err != nil {
		t.Fatal(err)
	}
	if err := attachment.ExpireStaging(ctx, api.Pool()); err != nil {
		t.Fatal(err)
	}
	var valid bool
	err := owner.QueryRow(ctx, `SELECT a.state='deleted' AND b.state='active' AND blob.ref_count=1 AND u.avatar_asset_id=b.id
		FROM core.media_assets a JOIN core.media_assets b ON b.blob_id=a.blob_id
		JOIN core.media_blobs blob ON blob.id=a.blob_id JOIN identity.users u ON u.id=b.owner_id
		WHERE a.id=$1 AND b.id=$2`, first, second).Scan(&valid)
	if err != nil || !valid {
		t.Fatal("expected only the published avatar to retain the shared blob", err)
	}
}
