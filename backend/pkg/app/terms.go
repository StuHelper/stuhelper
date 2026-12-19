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

func (a *API) termRoutes(read RoutePolicy) {
	const path = adminSchoolPath + "/terms"
	admin := adminPolicy(catalogManage, ScopeScoped)
	Register(a, op("GET", schoolPath+"/terms", "listTerms"), read, func(ctx context.Context, in *SchoolPathInput) (*output[[]reviews.Term], error) {
		return reviewOutput(reviewService(ctx, a.store.queries).Terms(ctx, in.School, false))
	})
	Register(a, op("GET", path, "listAdminTerms"), admin, func(ctx context.Context, in *SchoolPathInput) (*output[[]reviews.Term], error) {
		return reviewOutput(reviewService(ctx, a.store.queries).Terms(ctx, in.School, true))
	})
	Register(a, op("POST", path, "createTerm"), admin, func(ctx context.Context, in *createInput[createTerm]) (*output[reviews.Term], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !Current(ctx).IsSuperAdmin {
			return nil, invalid()
		}
		return reviewOutput(Run(ctx, a.Pool(), "term.create:"+Current(ctx).ID+":"+in.School, in.Key, b, func(tx pgx.Tx) (reviews.Term, error) {
			t, err := reviewService(ctx, sqlc.New(tx)).CreateTerm(ctx, in.School, reviews.Term{Code: b.Code, Name: b.Name, Status: b.Status, StartsOn: b.StartsOn, EndsOn: b.EndsOn})
			if err != nil {
				return t, err
			}
			return t, insertAudit(ctx, tx, Current(ctx).ID, auditEvent{action: "catalog.term.create", kind: "term", target: t.ID, reason: reason, after: t, scope: in.AuthorizationScope()})
		}))
	})
	Register(a, op("PATCH", path+"/{id}", "updateTerm"), adminPolicy(catalogManage, ScopeResource), func(ctx context.Context, in *patchInput[patchTerm]) (*output[reviews.Term], error) {
		if !currentSession(ctx).allows(catalogManage, in.AuthorizationScope()) {
			return nil, forbidden()
		}
		b := in.Body
		var result reviews.Term
		err := a.audited(ctx, b.Reason, func(tx pgx.Tx) (auditEvent, error) {
			s := reviewService(ctx, sqlc.New(tx))
			t, e := s.LockTerm(ctx, in.School, in.ID)
			if e != nil {
				return auditEvent{}, e
			}
			if b.Expected != t.Revision {
				return auditEvent{}, conflict()
			}
			before := t
			assign(&t.Name, b.Name)
			assign(&t.Code, b.Code)
			assign(&t.Status, b.Status)
			assign(&t.StartsOn, b.StartsOn)
			assign(&t.EndsOn, b.EndsOn)
			result, e = s.UpdateTerm(ctx, t)
			return auditEvent{action: "catalog.term.update", kind: "term", target: t.ID, before: before, after: result, scope: in.AuthorizationScope()}, e
		})
		return reviewOutput(result, err)
	})
}
