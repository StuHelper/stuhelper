package app

import (
	"context"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
)

type createTerm struct {
	CreateRecord
	Code     string `json:"code" minLength:"1" maxLength:"64"`
	StartsOn string `json:"starts_on" format:"date"`
	EndsOn   string `json:"ends_on" format:"date"`
}
type patchTerm struct {
	ExpectedRevision
	EditRecord
	Code     *string `json:"code,omitempty" minLength:"1" maxLength:"64"`
	StartsOn *string `json:"starts_on,omitempty" format:"date"`
	EndsOn   *string `json:"ends_on,omitempty" format:"date"`
}

func (a *routes) termRoutes(read RoutePolicy) {
	const path = adminSchoolPath + "/terms"
	admin := AdminPolicy(catalogManage, ScopeScoped)
	Register(a.API, op("GET", schoolPath+"/terms", "listTerms"), read, func(ctx context.Context, in *SchoolPathInput) (*output[[]reviews.Term], error) {
		return contentOutput(reviewService(ctx, a.Queries()).Terms(ctx, in.School, false))
	})
	Register(a.API, op("GET", path, "listAdminTerms"), AdminPolicy(catalogRead, ScopeScoped), func(ctx context.Context, in *SchoolPathInput) (*output[[]reviews.Term], error) {
		return contentOutput(reviewService(ctx, a.Queries()).Terms(ctx, in.School, true))
	})
	Register(a.API, op("POST", path, "createTerm"), admin, func(ctx context.Context, in *createInput[createTerm]) (*output[reviews.Term], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !Current(ctx).IsSuperAdmin {
			return nil, Invalid()
		}
		return contentOutput(RunAuthorized(ctx, ReplayOptions{Pool: a.Pool(), Scope: "term.create:" + Current(ctx).ID + ":" + in.School, Key: in.Key, Request: b, Authorize: func(tx pgx.Tx) error {
			if _, err := sqlc.New(tx).LockSchoolShare(ctx, in.School); err != nil {
				return err
			}
			_, err := AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), reason)
			return err
		}}, func(tx pgx.Tx) (reviews.Term, error) {
			t, err := reviewService(ctx, sqlc.New(tx)).CreateTerm(ctx, in.School, reviews.Term{Code: b.Code, Name: b.Name, Status: b.Status, StartsOn: b.StartsOn, EndsOn: b.EndsOn})
			if err != nil {
				return t, err
			}
			return t, InsertAudit(ctx, tx, Current(ctx).ID, AuditEvent{Action: "catalog.term.create", Kind: "term", Target: t.ID, Reason: reason, After: t, Scope: in.AuthorizationScope()})
		}))
	})
	Register(a.API, op("PATCH", path+"/{id}", "updateTerm"), admin, func(ctx context.Context, in *patchInput[patchTerm]) (*output[reviews.Term], error) {
		b := in.Body
		var result reviews.Term
		err := a.Audited(ctx, b.Reason, func(tx pgx.Tx) (AuditEvent, error) {
			s := reviewService(ctx, sqlc.New(tx))
			t, e := s.LockTerm(ctx, in.School, in.ID)
			if e != nil {
				return AuditEvent{}, e
			}
			if _, e = AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), b.Reason); e != nil {
				return AuditEvent{}, e
			}
			if b.Expected != t.Revision {
				return AuditEvent{}, Conflict()
			}
			before := t
			assign(&t.Name, b.Name)
			assign(&t.Code, b.Code)
			assign(&t.Status, b.Status)
			assign(&t.StartsOn, b.StartsOn)
			assign(&t.EndsOn, b.EndsOn)
			result, e = s.UpdateTerm(ctx, t)
			return AuditEvent{Action: "catalog.term.update", Kind: "term", Target: t.ID, Before: before, After: result, Scope: in.AuthorizationScope()}, e
		})
		return contentOutput(result, err)
	})
}
