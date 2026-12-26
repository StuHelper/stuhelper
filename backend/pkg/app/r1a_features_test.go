package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	imgpng "image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/favorites"
	"github.com/StuHelper/stuhelper/backend/internal/domains/feedback"
	"github.com/StuHelper/stuhelper/backend/internal/domains/groups"
	"github.com/StuHelper/stuhelper/backend/internal/domains/identity"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/notifications"
	"github.com/StuHelper/stuhelper/backend/internal/domains/openplatform"
	"github.com/StuHelper/stuhelper/backend/internal/domains/overview"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, color.RGBA{R: 32, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := imgpng.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadAsset(t *testing.T, c client, purpose, filename string, data []byte) string {
	t.Helper()
	sum := sha256.Sum256(data)
	initBody, _ := json.Marshal(map[string]any{
		"purpose":         purpose,
		"filename":        filename,
		"declared_size":   len(data),
		"expected_sha256": hex.EncodeToString(sum[:]),
	})
	up := decode[media.Upload](t, c.do("POST", "media/uploads", string(initBody), 200))
	upClient := c
	upClient.headers = map[string]string{
		"Content-Type":  "application/octet-stream",
		"Upload-Offset": "0",
	}
	fin := decode[media.Upload](t, upClient.do("PATCH", "media/uploads/"+up.ID+"/content", string(data), 200))
	if fin.Asset == "" {
		t.Fatalf("missing asset_id: %+v", fin)
	}
	return fin.Asset
}

func TestR1aReviewHistoriesAppendOnlyPrivilege(t *testing.T) {
	t.Parallel()
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	// Runtime role MUST be forbidden from UPDATE, DELETE, or TRUNCATE on core.review_histories!
	for _, stmt := range []string{
		`UPDATE core.review_histories SET body='tamper'`,
		`DELETE FROM core.review_histories`,
		`TRUNCATE core.review_histories`,
	} {
		if _, err := api.Pool().Exec(t.Context(), stmt); err == nil {
			t.Fatalf("runtime role was allowed to run: %s", stmt)
		}
	}
}

func TestR1aProfileScreeningAvatarPrivacyAndAdminUsers(t *testing.T) {
	t.Parallel()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	mPrincipal := member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	// 1. Enable nickname & avatar screening with 'refer' mode.
	scr := decode[identity.ProfileScreeningSettings](t, root.do("GET", "admin/profile-screening", "", 200))
	updScr := decode[identity.ProfileScreeningSettings](t, root.do("PUT", "admin/profile-screening", fmt.Sprintf(`{"expected_revision":%d,"nickname_enabled":true,"nickname_rule":"refer","avatar_enabled":true,"avatar_rule":"refer","reason":"enable screening"}`, scr.Revision), 200))
	if !updScr.AvatarEnabled || updScr.AvatarRule != "refer" || !updScr.NicknameEnabled {
		t.Fatalf("unexpected screening settings: %+v", updScr)
	}

	// H1: External avatar_url MUST be rejected under avatar_rule='refer' so it cannot bypass moderation.
	member.do("PATCH", "profile/me", `{"expected_revision":1,"avatar_url":"https://example.com/bypass.png"}`, 422)

	// 2. Upload profile avatar & submit pending nickname + avatar.
	pngBytes := tinyPNG(t)
	assetID := uploadAsset(t, member, "profile_avatar", "me.png", pngBytes)
	prof := decode[identity.Profile](t, member.do("PATCH", "profile/me", fmt.Sprintf(`{"expected_revision":1,"display_name":"Pending Nick","avatar_asset_id":%q,"privacy_settings":{"show_grade":true},"group_card_consent":{"school":true,"nickname":true}}`, assetID), 200))
	if prof.AvatarReviewState != "pending" || prof.DisplayNameReviewState != "pending" || prof.PendingDisplayName != "Pending Nick" || !prof.Privacy.ShowGrade || !prof.GroupCardConsent.School {
		t.Fatalf("unexpected pending profile: %+v", prof)
	}

	// 3. Public profile & avatar endpoint MUST NOT leak pending nickname or pending avatar!
	anon := client{t: t, api: api}
	pubBefore := anon.do("GET", "users/member", "", 200).Body.String()
	if strings.Contains(pubBefore, "Pending Nick") {
		t.Fatalf("pending display_name leaked to public profile: %s", pubBefore)
	}
	anon.do("GET", "users/member/avatar", "", 404)

	// 4. M1 + H4: Scoped module=profiles moderator can preview pending avatar, module=reviews moderator gets 403,
	//    and Overview moderation card links to /moderation/queue?module=profiles.
	profMod, _ := addLocalUser(t, owner, api, "prof_mod", "Profiles Moderator")
	revMod, _ := addLocalUser(t, owner, api, "rev_mod", "Reviews Moderator")
	modRole := root.createRole("scoped_mod_r1a", "moderation.decide")
	root.grant("prof_mod", modRole, `,"module":"profiles"`)
	root.grant("rev_mod", modRole, `,"module":"reviews"`)
	revMod.do("GET", "admin/profiles/"+mPrincipal.ID+"/pending-avatar", "", 403)
	scopedPv := profMod.do("GET", "admin/profiles/"+mPrincipal.ID+"/pending-avatar", "", 200)
	if !bytes.Equal(scopedPv.Body.Bytes(), pngBytes) || scopedPv.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("scoped pending avatar preview mismatch: len=%d cc=%s", scopedPv.Body.Len(), scopedPv.Header().Get("Cache-Control"))
	}
	ov := decode[overview.OverviewResponse](t, root.do("GET", "admin/overview", "", 200))
	foundModCard := false
	for _, card := range ov.Cards {
		if card.Key == "moderation.profiles" {
			foundModCard = true
			if card.RoutePath != "/moderation/queue?module=profiles" || card.Count != 2 {
				t.Fatalf("unexpected moderation.profiles overview card: %+v", card)
			}
		}
	}
	if !foundModCard {
		t.Fatalf("missing moderation.profiles overview card: %+v", ov.Cards)
	}

	// Moderator previews pending avatar and approves both profile tasks.
	pendPv := root.do("GET", "admin/profiles/"+mPrincipal.ID+"/pending-avatar", "", 200)
	if !bytes.Equal(pendPv.Body.Bytes(), pngBytes) || pendPv.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("pending avatar preview mismatch: len=%d cc=%s", pendPv.Body.Len(), pendPv.Header().Get("Cache-Control"))
	}
	tasks := decode[appcore.TaskPage](t, root.do("GET", "admin/moderation/tasks?state=waiting&module=profiles", "", 200))
	if len(tasks.Items) != 2 {
		t.Fatalf("expected 2 waiting profile moderation tasks, got %d", len(tasks.Items))
	}
	for _, tk := range tasks.Items {
		root.do("POST", decisionPath(tk.ID), `{"expected_revision":1,"action":"approve","reason":"looks good"}`, 200)
	}

	// 5. Public profile & avatar now serve the approved nickname & PNG bytes (with PublicETag + Vary: Accept-Language)!
	pubAfterResp := anon.do("GET", "users/member", "", 200)
	pubAfter := pubAfterResp.Body.String()
	if !strings.Contains(pubAfter, "Pending Nick") || !strings.Contains(pubAfter, "/api/v1/users/member/avatar") {
		t.Fatalf("approved profile not live: %s", pubAfter)
	}
	if pubAfterResp.Header().Get("Vary") != "Accept-Language" {
		t.Fatalf("expected Vary: Accept-Language on CachePublicETag, got %q", pubAfterResp.Header().Get("Vary"))
	}
	avResp := anon.do("GET", "users/member/avatar", "", 200)
	if !bytes.Equal(avResp.Body.Bytes(), pngBytes) || avResp.Header().Get("ETag") == "" || avResp.Header().Get("Vary") != "Accept-Language" {
		t.Fatalf("approved avatar response invalid: len=%d etag=%q vary=%q", avResp.Body.Len(), avResp.Header().Get("ETag"), avResp.Header().Get("Vary"))
	}

	// M3: Community posts/comments & Group members/join-requests resolve hosted avatar_asset_id to /api/v1/users/{username}/avatar!
	root.do("PUT", "admin/policies/community.default_moderation_mode", `{"school":"east","value":"published","expected_revision":0}`, 200)
	postRec := decode[community.CommunityReceipt](t, member.do("POST", "schools/east/community/posts", `{"zone":"square","channel":"campus","title":"Avatar Post","body":"Check hosted avatar"}`, 200))
	postDetail := member.do("GET", "community/posts/"+postRec.Code, "", 200).Body.String()
	if !strings.Contains(postDetail, `"/api/v1/users/member/avatar"`) {
		t.Fatalf("community post detail missing hosted avatar URL: %s", postDetail)
	}
	postList := member.do("GET", "schools/east/community/posts", "", 200).Body.String()
	if !strings.Contains(postList, `"/api/v1/users/member/avatar"`) {
		t.Fatalf("community post list missing hosted avatar URL: %s", postList)
	}
	member.do("POST", "community/posts/"+postRec.Code+"/comments", `{"body":"Hosted avatar comment"}`, 200)
	commentList := member.do("GET", "community/posts/"+postRec.Code+"/comments", "", 200).Body.String()
	if !strings.Contains(commentList, `"/api/v1/users/member/avatar"`) {
		t.Fatalf("community comments missing hosted avatar URL: %s", commentList)
	}
	grpRec := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"study","name":"Avatar Group","join_mode":"open","visibility":"school"}`, 200))
	grpMembers := member.do("GET", "groups/"+grpRec.ID+"/members", "", 200).Body.String()
	if !strings.Contains(grpMembers, `"/api/v1/users/member/avatar"`) {
		t.Fatalf("group members missing hosted avatar URL: %s", grpMembers)
	}
	// Turning show_avatar=false hides /users/{username}/avatar immediately.
	member.do("PATCH", "profile/me", `{"expected_revision":4,"privacy_settings":{"show_avatar":false}}`, 200)
	anon.do("GET", "users/member/avatar", "", 404)

	// 6. Admin Users list, detail, sessions force-revoke, and Closures management!
	usersPage := decode[identity.AdminUserPage](t, root.do("GET", "admin/users?q=member", "", 200))
	if len(usersPage.Items) == 0 {
		t.Fatal("expected member in admin users list")
	}
	userDet := decode[identity.AdminUserDetail](t, root.do("GET", "admin/users/"+mPrincipal.ID, "", 200))
	if userDet.Username != "member" || userDet.ActiveSessionCount < 1 {
		t.Fatalf("unexpected admin user detail: %+v", userDet)
	}
	sessList := root.do("GET", "admin/users/"+mPrincipal.ID+"/sessions", "", 200)
	if strings.Contains(sessList.Body.String(), "token") {
		t.Fatalf("session list leaked token: %s", sessList.Body.String())
	}
	sessions := decode[[]identity.AdminUserSession](t, sessList)
	if len(sessions) < 1 {
		t.Fatal("expected at least 1 active session")
	}
	// Request closure -> visible in admin/closures -> admin force-cancels!
	member.do("POST", "profile/closure", "", 200)
	closures := decode[identity.AdminClosurePage](t, root.do("GET", "admin/closures?status=closing&actionable=true", "", 200))
	if len(closures.Items) != 1 || closures.Items[0].ID != mPrincipal.ID {
		t.Fatalf("expected member in actionable closures: %+v", closures.Items)
	}
	root.do("POST", "admin/closures/"+mPrincipal.ID+"/cancel", `{"reason":"support verified"}`, 204)
	if decode[appcore.Principal](t, member.do("GET", "auth/session", "", 200)).ClosureEffectiveAt != nil {
		t.Fatal("closure was not cancelled by admin")
	}
	// Admin force-revokes all sessions -> member immediately loses access (401)!
	revRes := decode[identity.RevokeResult](t, root.do("POST", "admin/users/"+mPrincipal.ID+"/sessions/revoke-all", `{"reason":"compromised"}`, 200))
	if revRes.Revoked < 1 {
		t.Fatalf("expected revoked >= 1, got %+v", revRes)
	}
	member.do("GET", "auth/session", "", 401)
	_ = owner
}

func TestR1aReviewsHistoryFTSSearchPopularFavoritesExportFeedbackOpenPlatform(t *testing.T) {
	t.Parallel()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	mPrincipal := member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses?campus=main&sort=code", "", 200))
	course := courses.Items[0]
	terms := decode[[]struct{ ID string `json:"id"` }](t, member.do("GET", "schools/east/terms", "", 200))
	var teacherID string
	if err := owner.QueryRow(t.Context(), `SELECT teacher_id::text FROM core.course_teachers WHERE course_id=$1 LIMIT 1`, course.ID).Scan(&teacherID); err != nil {
		t.Fatal(err)
	}

	// 1. Reviews edit history + FTS search.
	rev := decode[reviews.Review](t, member.do("POST", "schools/east/reviews", fmt.Sprintf(`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,"teacher_ids":[%q],"title":"Quantum Algorithms","body":"Superb dynamic programming examples","ratings":{"recommendation":5,"quality":5,"difficulty":4,"workload":3,"grading":5}}`, course.ID, terms[0].ID, teacherID), 200))
	member.do("PATCH", "reviews/"+rev.ShortCode, `{"expected_revision":1,"title":"Quantum Algorithms Updated","body":"Even better graph theory notes"}`, 200)
	histResp := root.do("GET", "admin/reviews/"+rev.ID+"/history", "", 200)
	if strings.Contains(histResp.Body.String(), mPrincipal.ID) {
		t.Fatalf("review history leaked author_id: %s", histResp.Body.String())
	}
	hist := decode[[]reviews.ReviewHistoryEntry](t, histResp)
	if len(hist) != 2 || hist[0].Revision != 2 || hist[0].ChangeOrigin != "edit" || hist[1].Revision != 1 || hist[1].Title != "Quantum Algorithms" {
		t.Fatalf("unexpected review edit history: %+v", hist)
	}
	searchRes := decode[catalog.SearchPage](t, member.do("GET", "search?school=east&kind=review&q=graph", "", 200))
	if len(searchRes.Items) == 0 || searchRes.Items[0].Kind != "review" {
		t.Fatalf("review FTS search missed updated review: %+v", searchRes.Items)
	}

	// 2. Course visit, recent courses, heat weights, and popular search.
	member.do("POST", "schools/east/courses/"+course.ShortCode+"/visit", "", 200)
	recent := decode[[]catalog.RecentCourse](t, member.do("GET", "me/recent-courses?school=east", "", 200))
	if len(recent) != 1 || recent[0].ShortCode != course.ShortCode {
		t.Fatalf("unexpected recent courses: %+v", recent)
	}
	hw := decode[catalog.SearchHeatSettings](t, root.do("GET", "admin/search/heat-weights", "", 200))
	root.do("PUT", "admin/search/heat-weights", fmt.Sprintf(`{"expected_revision":%d,"view_weight":2.0,"favorite_weight":4.0,"review_weight":5.0,"interaction_weight":1.0,"window_days":30,"min_samples":1,"reason":"tune"}`, hw.Revision), 200)
	pop := decode[catalog.PopularResponse](t, member.do("GET", "schools/east/search/popular?kind=course", "", 200))
	if len(pop.Items) == 0 || pop.Items[0].ShortCode != course.ShortCode {
		t.Fatalf("unexpected popular courses: %+v", pop)
	}

	// 3. Favorites export with resolved routes.
	member.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":"course","target_id":%q}`, course.ID), 200)
	exp := decode[favorites.FavoriteExport](t, member.do("GET", "favorites/export", "", 200))
	if len(exp.Folders) == 0 || len(exp.Items) != 1 || exp.Items[0].RoutePath != "/schools/east/courses/"+course.ShortCode {
		t.Fatalf("unexpected favorites export: %+v", exp)
	}

	// 4. 4-box notifications (verification box, without mutating global notification registry).
	if _, err := owner.Exec(t.Context(), `INSERT INTO core.notifications(owner_id,box,kind,source_module,target_kind,title_key) VALUES ($1,'verification','business','identity','profile','profile.nickname_approved')`, mPrincipal.ID); err != nil {
		t.Fatal(err)
	}
	unread := decode[notifications.UnreadSummary](t, member.do("GET", "notifications/unread-count", "", 200))
	if unread.ByBox.Verification != 1 {
		t.Fatalf("expected verification unread=1, got %+v", unread)
	}
	vPage := decode[notifications.NotificationPage](t, member.do("GET", "notifications?box=verification", "", 200))
	if len(vPage.Items) != 1 || vPage.Items[0].Box != "verification" {
		t.Fatalf("unexpected verification notifications: %+v", vPage.Items)
	}

	// 5. Member Web Feedback Tickets + Attachments + Admin Reply (hiding internal_note from member!).
	attAsset := uploadAsset(t, member, "feedback_attachment", "note.txt", []byte("repro steps"))
	tk := decode[feedback.MemberFeedbackDetail](t, member.do("POST", "feedback/tickets", fmt.Sprintf(`{"category":"bug","subject":"Search glitch","body":"See attachment","media_asset_ids":[%q]}`, attAsset), 200))
	member.do("POST", "me/feedback/tickets/"+tk.ID+"/messages", `{"body":"More context"}`, 200)
	root.do("PATCH", "admin/feedback/tickets/"+tk.ID, `{"expected_revision":2,"state":"processing","internal_note":"TOP SECRET TRIAGE NOTE","reason":"triage"}`, 200)
	root.do("POST", "admin/feedback/tickets/"+tk.ID+"/replies", `{"body":"Fixed in next release"}`, 200)
	adminTk := decode[feedback.AdminFeedbackDetail](t, root.do("GET", "admin/feedback/tickets/"+tk.ID, "", 200))
	if adminTk.InternalNote != "TOP SECRET TRIAGE NOTE" || len(adminTk.Messages) < 3 || len(adminTk.Messages[0].Attachments) != 1 {
		t.Fatalf("unexpected admin feedback detail: %+v", adminTk)
	}
	attDl := root.do("GET", "admin/feedback/tickets/"+tk.ID+"/attachments/"+adminTk.Messages[0].Attachments[0].ID, "", 200)
	if attDl.Body.String() != "repro steps" || attDl.Header().Get("Cache-Control") != "no-store" || !strings.Contains(attDl.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("unexpected attachment download: body=%q hdr=%v", attDl.Body.String(), attDl.Header())
	}
	memberTkResp := member.do("GET", "me/feedback/tickets/"+tk.ID, "", 200)
	if strings.Contains(memberTkResp.Body.String(), "TOP SECRET") || !strings.Contains(memberTkResp.Body.String(), "Fixed in next release") {
		t.Fatalf("member ticket leaked internal_note or missed reply: %s", memberTkResp.Body.String())
	}

	// 6. Open Platform: teachers, public_reviews (zero author PII), daily quota 429, deletion notices & overdue notices!
	root.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)
	appRes := decode[openplatform.OAuthApp](t, member.do("POST", "me/developer-apps", `{"name":"Public Reader","client_type":"confidential","allowed_scopes":["catalog:read","public_reviews:read"],"grant_types":["client_credentials"]}`, 200))
	if appRes.DailyQuota != 10000 {
		t.Fatalf("expected default daily_quota=10000, got %d", appRes.DailyQuota)
	}
	updQuota := decode[openplatform.OAuthApp](t, root.do("PATCH", "admin/open-platform/apps/"+appRes.ID+"/quota", fmt.Sprintf(`{"expected_revision":%d,"daily_quota":500,"reason":"pilot"}`, appRes.Revision), 200))
	if updQuota.DailyQuota != 500 {
		t.Fatalf("expected updated daily_quota=500, got %d", updQuota.DailyQuota)
	}
	// Pre-fill daily quota to 498/500 so 2 calls succeed and the 3rd exhausts quota -> 429.
	if _, err := owner.Exec(t.Context(), `INSERT INTO platform.oauth_daily_quotas(app_id,day,used) VALUES ($1,current_date,498)`, appRes.ID); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"grant_type": {"client_credentials"}, "scope": {"catalog:read public_reviews:read"}}
	tokReq := httptest.NewRequest(http.MethodPost, "/api/v1/oauth/token", strings.NewReader(form.Encode()))
	tokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokReq.SetBasicAuth(appRes.ClientID, appRes.ClientSecret)
	tokRec := httptest.NewRecorder()
	api.ServeHTTP(tokRec, tokReq)
	var tok struct{ AccessToken string `json:"access_token"` }
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tok)

	callOpen := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/"+path, nil)
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}
	if w := callOpen("open/schools/east/teachers"); w.Code != 200 {
		t.Fatalf("open teachers failed: %d %s", w.Code, w.Body.String())
	}
	revOpen := callOpen("open/schools/east/reviews")
	if revOpen.Code != 200 || strings.Contains(revOpen.Body.String(), mPrincipal.ID) || !strings.Contains(revOpen.Body.String(), "Quantum Algorithms Updated") {
		t.Fatalf("open reviews invalid or leaked PII: %d %s", revOpen.Code, revOpen.Body.String())
	}
	// 3rd call exceeds daily_quota=2 -> 429 rate_limited!
	if w := callOpen("open/schools/east/teachers"); w.Code != 429 {
		t.Fatalf("expected 429 after quota exceeded, got %d %s", w.Code, w.Body.String())
	}

	// Deletion notices: insert user grant & revoke -> notice created -> overdue query -> acknowledge -> 2nd ack 409!
	if _, err := owner.Exec(t.Context(), `INSERT INTO platform.oauth_user_grants(app_id,user_id,scopes) VALUES ($1,$2,ARRAY['catalog:read'])`, appRes.ID, mPrincipal.ID); err != nil {
		t.Fatal(err)
	}
	member.do("DELETE", "me/oauth-grants/"+appRes.ID, "", 204)
	if _, err := owner.Exec(t.Context(), `UPDATE platform.oauth_deletion_notices SET created_at=now()-interval '10 days' WHERE app_id=$1`, appRes.ID); err != nil {
		t.Fatal(err)
	}
	overdue := decode[[]openplatform.OverdueNoticeApp](t, root.do("GET", "admin/open-platform/overdue-notices?older_than_days=7", "", 200))
	if len(overdue) != 1 || overdue[0].AppID != appRes.ID || overdue[0].PendingCount != 1 {
		t.Fatalf("expected 1 overdue app, got %+v", overdue)
	}
	listNoticesReq := httptest.NewRequest(http.MethodGet, "/api/v1/open/notices?status=pending", nil)
	listNoticesReq.SetBasicAuth(appRes.ClientID, appRes.ClientSecret)
	listNoticesRec := httptest.NewRecorder()
	api.ServeHTTP(listNoticesRec, listNoticesReq)
	if listNoticesRec.Code != 200 {
		t.Fatalf("open notices failed: %d %s", listNoticesRec.Code, listNoticesRec.Body.String())
	}
	notices := decode[openplatform.DeletionNoticePage](t, listNoticesRec)
	if len(notices.Items) != 1 || notices.Items[0].Reason != "grant_revoked" {
		t.Fatalf("unexpected deletion notices: %+v", notices)
	}
	ack := func(wantStatus int) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/open/notices/"+notices.Items[0].ID+"/acknowledge", strings.NewReader(`{"acknowledgement":"deleted","ack_note":"purged"}`))
		req.Header.Set("Content-Type", "application/json")
		req.SetBasicAuth(appRes.ClientID, appRes.ClientSecret)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		if rec.Code != wantStatus {
			t.Fatalf("ack notice expected %d, got %d %s", wantStatus, rec.Code, rec.Body.String())
		}
	}
	ack(200)
	ack(409)
}

func TestR1aConcurrentCourseVisitAndPopularRefresh(t *testing.T) {
	t.Parallel()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	peer, _ := addLocalUser(t, owner, api, "visit_peer", "Visit Peer")

	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses?campus=main&sort=code", "", 200))
	if len(courses.Items) < 2 {
		t.Fatalf("expected at least 2 seeded courses, got %d", len(courses.Items))
	}
	hw := decode[catalog.SearchHeatSettings](t, root.do("GET", "admin/search/heat-weights", "", 200))
	root.do("PUT", "admin/search/heat-weights", fmt.Sprintf(`{"expected_revision":%d,"view_weight":2.0,"favorite_weight":4.0,"review_weight":5.0,"interaction_weight":1.0,"window_days":30,"min_samples":1,"reason":"tune"}`, hw.Revision), 200)

	var wg sync.WaitGroup
	errCh := make(chan error, 64)
	visitUser := func(c client, idx int) {
		defer wg.Done()
		for i := range 8 {
			code := courses.Items[(idx+i)%len(courses.Items)].ShortCode
			req := httptest.NewRequest(http.MethodPost, "/api/v1/schools/east/courses/"+code+"/visit", nil)
			req.Header.Set("Origin", localOrigin)
			for _, ck := range c.cookies {
				req.AddCookie(ck)
				if ck.Name == "stuhelper_csrf" {
					req.Header.Set("X-CSRF-Token", ck.Value)
				}
			}
			rec := httptest.NewRecorder()
			api.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				errCh <- fmt.Errorf("visit status %d: %s", rec.Code, rec.Body.String())
				return
			}
		}
	}
	for i := range 4 {
		wg.Add(1)
		if i%2 == 0 {
			go visitUser(member, i)
		} else {
			go visitUser(peer, i)
		}
	}
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q := sqlc.New(api.Pool())
			for range 8 {
				if err := q.RefreshPopularRankings(t.Context()); err != nil {
					errCh <- fmt.Errorf("RefreshPopularRankings: %w", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
	if err := sqlc.New(api.Pool()).RefreshPopularRankings(t.Context()); err != nil {
		t.Fatal(err)
	}
	pop := decode[catalog.PopularResponse](t, member.do("GET", "schools/east/search/popular?kind=course", "", 200))
	if len(pop.Items) == 0 {
		t.Fatal("expected popular courses after concurrent visits and refreshes")
	}
}
