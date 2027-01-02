package reviews

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

//go:embed rating-defaults.gen.json
var defaultsJSON []byte

var builtin = func() map[string]string {
	var texts map[string]string
	if err := json.Unmarshal(defaultsJSON, &texts); err != nil || len(texts) != 240 {
		panic("invalid rating defaults")
	}
	return texts
}()

type ReviewPresentation struct {
	RatingTexts    map[string]string `json:"rating_texts" doc:"Effective labels, keyed by locale.dimension.level."`
	Revision       int64             `json:"revision"`
	GlobalRevision int64             `json:"global_revision"`
}
type PresentationSettings struct {
	ReviewPresentation
	Configured map[string]string `json:"configured"`
}
type PresentationChange struct {
	RatingTexts map[string]string `json:"rating_texts" maxProperties:"240"`
	Expected    int64             `json:"expected_revision" minimum:"0"`
	Reason      string            `json:"reason" minLength:"1" maxLength:"500"`
}

func validTexts(values map[string]string) bool {
	if values == nil {
		return false
	}
	for k, v := range values {
		if builtin[k] == "" || strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > 100 || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return false
		}
	}
	return true
}

func presentation(ctx context.Context, q *sqlc.Queries, school string) (PresentationSettings, error) {
	school = strings.TrimPrefix(school, "*")
	out := PresentationSettings{ReviewPresentation: ReviewPresentation{RatingTexts: maps.Clone(builtin)}, Configured: map[string]string{}}
	rows, err := q.ReviewPresentationRows(ctx, school)
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		var texts map[string]string
		if json.Unmarshal(row.RatingTexts, &texts) != nil || !validTexts(texts) {
			return out, errors.New("invalid rating texts")
		}
		maps.Copy(out.RatingTexts, texts)
		if row.ScopeSchool == "" {
			out.GlobalRevision = row.Revision
		}
		if row.ScopeSchool == school {
			out.Configured = texts
			out.Revision = row.Revision
		}
	}
	return out, nil
}

func (a *routes) presentationRoutes(read appcore.RoutePolicy) {
	appcore.Register(a.API, op("GET", schoolReviews+"/presentation", "getReviewPresentation"), read, func(ctx context.Context, in *SchoolPathInput) (*output[ReviewPresentation], error) {
		if ok, err := a.Queries().ActiveSchoolExists(ctx, in.School); err != nil {
			return nil, err
		} else if !ok {
			return nil, appcore.NotFound()
		}
		p, err := presentation(ctx, a.Queries(), in.School)
		return contentOutput(p.ReviewPresentation, err)
	})
	const path = adminReviews + "/presentation/{school_scope}"
	const permission = "moderation.configure"
	admin := appcore.AdminPolicy(permission, appcore.ScopeScoped)
	appcore.Register(a.API, op("GET", path, "getReviewPresentationSettings"), admin, func(ctx context.Context, in *appcore.ModerationPolicyScope) (*output[PresentationSettings], error) {
		return contentOutput(presentation(ctx, a.Queries(), in.School))
	})
	appcore.Register(a.API, op("PUT", path, "updateReviewPresentationSettings"), admin, func(ctx context.Context, in *struct {
		appcore.ModerationPolicyKey
		Body PresentationChange
	}) (*output[appcore.Revision], error) {
		if !validTexts(in.Body.RatingTexts) || strings.TrimSpace(in.Body.Reason) == "" {
			return nil, appcore.Invalid()
		}
		actor := appcore.Current(ctx).ID
		opts := appcore.ReplayOptions{Pool: a.Pool(), Scope: "review.presentation:" + actor + ":" + in.School, Key: in.Key, Request: in.Body, Authorize: func(tx pgx.Tx) error {
			if in.School != "*" {
				if _, err := sqlc.New(tx).LockSchoolShare(ctx, in.School); err != nil {
					return err
				}
			}
			_, err := appcore.AuthorizeInTx(ctx, tx, permission, in.AuthorizationScope(), in.Body.Reason)
			return err
		}}
		return contentOutput(appcore.RunAuthorized(ctx, opts, func(tx pgx.Tx) (appcore.Revision, error) {
			q := sqlc.New(tx)
			before, err := presentation(ctx, q, in.School)
			if err != nil {
				return appcore.Revision{}, err
			}
			raw, err := json.Marshal(in.Body.RatingTexts)
			if err != nil {
				return appcore.Revision{}, err
			}
			rev, err := q.SaveReviewPresentation(ctx, sqlc.SaveReviewPresentationParams{School: strings.TrimPrefix(in.School, "*"), Texts: raw, Expected: in.Body.Expected})
			if errors.Is(err, pgx.ErrNoRows) {
				return appcore.Revision{}, appcore.Conflict()
			}
			if err != nil {
				return appcore.Revision{}, err
			}
			return appcore.Revision{Revision: rev}, appcore.InsertAudit(ctx, tx, actor, appcore.AuditEvent{Action: "reviews.presentation.update", Kind: "review_presentation", Target: in.School, Scope: in.AuthorizationScope(), Before: before.Configured, After: in.Body.RatingTexts, Reason: in.Body.Reason})
		}))
	})
}
