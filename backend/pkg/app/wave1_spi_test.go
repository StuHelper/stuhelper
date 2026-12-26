package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type schoolLookup struct {
	ID string `path:"id" format:"uuid"`
}

func (s *schoolLookup) EligibilitySchool(ctx context.Context, a *API) (string, error) {
	return a.Queries().GetSchoolSlugByID(ctx, s.ID)
}

type waveHooks struct {
	name    string
	denied  bool
	checks  []EligibilityInput
	scopes  []string
	handled int
}

func (e *waveHooks) Capability() string { return e.name }
func (e *waveHooks) Register(a *API) {
	p := RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: Protected, Consent: Required, EligibilityAction: "content.enter"}
	Register(a, op("GET", "/api/v1/schools/{school}/by-uri", "waveByURI"), p, func(_ context.Context, _ *struct {
		School string `path:"school"`
	}) (*struct{}, error) { e.handled++; return &struct{}{}, nil })
	p.EligibilityAction = "read_full"
	Register(a, op("GET", "/api/v1/by-resource/{id}", "waveByResource"), p, func(_ context.Context, _ *schoolLookup) (*struct{}, error) {
		e.handled++
		return &struct{}{}, nil
	})
}
func (e *waveHooks) CheckEligibility(_ context.Context, in EligibilityInput) (EligibilityDecision, error) {
	e.checks = append(e.checks, in)
	return EligibilityDecision{Allowed: !e.denied, MissingConditions: []string{"membership"}}, nil
}
func (e *waveHooks) Check(_ context.Context, in GuardInput) *Problem {
	if in.ScopeOnly {
		e.scopes = append(e.scopes, in.School)
	}
	return nil
}
func (*waveHooks) VerifiedTeacher(context.Context, Tx, string, string) (VerifiedTeacherInfo, error) {
	return VerifiedTeacherInfo{Verified: true, TeacherIDs: []string{"teacher"}, DisplayName: "Name", Department: "Faculty", Gender: "F", ShowTeacherBadge: true}, nil
}
func (*waveHooks) CanTeacherReply(_ context.Context, _ Tx, _, _ string, teacherIDs []string) (bool, error) {
	return slices.Contains(teacherIDs, "teacher"), nil
}
func (*waveHooks) PublicProfileFacts(_ context.Context, _ Tx, _, school string) (PublicProfileFacts, error) {
	if school != "east" {
		return PublicProfileFacts{}, errors.New("wrong scope")
	}
	return PublicProfileFacts{Badge: "Badge", Department: "Faculty", Grade: "Year"}, nil
}
func (*waveHooks) ReadFeedbackAttachment(_ context.Context, _ Tx, ticket, attachment string) ([]byte, error) {
	if ticket == "ticket" && attachment == "attachment" {
		return []byte("content"), nil
	}
	return nil, NotFound()
}

func TestWave1EligibilityAndProviders(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	hooks := &waveHooks{name: "wave", denied: true}
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true}, hooks)
	c := client{t: t, api: api}
	uid := c.login("member").ID
	school, err := api.Queries().GetActiveSchoolIDBySlug(ctx, "east")
	if err != nil {
		t.Fatal(err)
	}
	c.do("GET", "schools/east/by-uri", "", 403)
	if len(hooks.checks) > 0 {
		t.Fatal("eligibility ran before consent")
	}
	c.do("POST", "auth/consents", defaultConsentsBody, 200)
	for i, path := range []string{"schools/east/by-uri", "by-resource/" + school + "?school=west"} {
		r := c.do("GET", path, "", 403)
		if r.Header().Get("X-Eligibility-Missing") != "membership" || len(hooks.checks) != i+1 || hooks.handled != 0 {
			t.Fatal("denied route reached handler", path, r.Header())
		}
		check := hooks.checks[i]
		if check.School != "east" || check.Principal.ID != uid || check.Action != []string{"content.enter", "read_full"}[i] || check.Operation == "" {
			t.Fatal(check)
		}
	}
	if !slices.Equal(hooks.scopes, []string{"east"}) {
		t.Fatal(hooks.scopes)
	}
	hooks.denied = false
	c.do("GET", "by-resource/"+school, "", 204)
	c.do("GET", "schools/east/by-uri", "", 204)
	if hooks.handled != 2 {
		t.Fatal("authorized route blocked")
	}

	c.do("PATCH", "profile/me", `{"expected_revision":1,"preferred_school":"east","privacy_settings":{"show_grade":true,"show_department":false}}`, 200)
	facts := decode[PublicProfileFacts](t, c.do("GET", "users/member", "", 200))
	if facts.Badge != "Badge" || facts.Department != "" || facts.Grade != "Year" {
		t.Fatal(facts)
	}
	c.do("PATCH", "profile/me", `{"expected_revision":2,"privacy_settings":{"show_school":false}}`, 200)
	if facts = decode[PublicProfileFacts](t, c.do("GET", "users/member", "", 200)); facts != (PublicProfileFacts{}) {
		t.Fatal("school facts not hidden")
	}
	revoked := errors.New("revoked")
	err = pgx.BeginFunc(ctx, api.Pool(), func(tx pgx.Tx) error {
		info, err := api.VerifiedTeacher(ctx, tx, uid, school)
		if err != nil || !info.ShowTeacherBadge || info.Department != "Faculty" || info.Gender != "F" || info.DisplayName != "Name" {
			return errors.New("teacher disclosure missing")
		}
		if allowed, err := api.CanTeacherReply(ctx, tx, uid, school, info.TeacherIDs); err != nil || !allowed {
			return errors.New("teacher reply unavailable")
		}
		if data, err := api.ReadFeedbackAttachment(ctx, tx, "ticket", "attachment"); err != nil || string(data) != "content" {
			return errors.New("attachment missing")
		}
		_, err = SyncUserEnrollments(ctx, tx, uid, school, EnrollmentSyncResult{
			Authorized: true, SourceID: "school", SourceRevision: 1, FetchedAt: time.Now(), Complete: true,
			VerifyInTx: func(_ context.Context, verify Tx) error {
				if verify != tx {
					return errors.New("different transaction")
				}
				return revoked
			},
		})
		return err
	})
	if !errors.Is(err, revoked) {
		t.Fatal("enrollment fence did not run in caller transaction", err)
	}
	if _, err := New(hooks, &waveHooks{name: "duplicate"}).Build(Config{}, nil); err == nil {
		t.Fatal("duplicate singleton providers accepted")
	}
}

func TestWave1EligibilityMetadata(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path, action string
		auth         appcore.AuthMode
		consent      appcore.ConsentMode
	}{
		{"/resource", "read_full", Member, Required},
		{"/{school}", "invalid action", Member, Required},
		{"/{school}", "read_full", Public, Exempt},
		{"/{school}", "read_full", Member, Exempt},
	} {
		a := appcore.NewAPI(Config{})
		p := RoutePolicy{Auth: tc.auth, Cache: CacheNoStore, Guard: Protected, Consent: tc.consent, EligibilityAction: tc.action}
		Register(a, op("GET", tc.path, "badMetadata"), p, func(context.Context, *struct{}) (*struct{}, error) { return &struct{}{}, nil })
		if err := a.VerifyRoutes(); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
}
