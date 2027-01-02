package catalog

import (
	"context"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type createTerm struct {
	CreateRecord
	Code     string `json:"code" minLength:"1" maxLength:"64"`
	StartsOn string `json:"starts_on" format:"date"`
	EndsOn   string `json:"ends_on" format:"date"`
}
type patchTerm struct {
	appcore.ExpectedRevision
	EditRecord
	Code     *string `json:"code,omitempty" minLength:"1" maxLength:"64"`
	StartsOn *string `json:"starts_on,omitempty" format:"date"`
	EndsOn   *string `json:"ends_on,omitempty" format:"date"`
}

func (a *routes) termRoutes(read appcore.RoutePolicy) {
	const path = adminSchoolPath + "/terms"
	admin := appcore.AdminPolicy(catalogManage, appcore.ScopeScoped)
	appcore.Register(a.API, op("GET", schoolPath+"/terms", "listTerms"), read, func(ctx context.Context, in *SchoolPathInput) (*output[[]academic.Term], error) {
		return catalogOutput(academic.Terms(ctx, a.Queries(), in.School, false))
	})
	appcore.Register(a.API, op("GET", path, "listAdminTerms"), appcore.AdminPolicy(catalogRead, appcore.ScopeScoped), func(ctx context.Context, in *SchoolPathInput) (*output[[]academic.Term], error) {
		return catalogOutput(academic.Terms(ctx, a.Queries(), in.School, true))
	})
	appcore.Register(a.API, op("POST", path, "createTerm"), admin, func(ctx context.Context, in *createInput[createTerm]) (*output[academic.Term], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
			return nil, appcore.Invalid()
		}
		return catalogOutput(appcore.RunAuthorized(ctx, appcore.ReplayOptions{Pool: a.Pool(), Scope: "term.create:" + appcore.Current(ctx).ID + ":" + in.School, Key: in.Key, Request: b, Authorize: func(tx pgx.Tx) error {
			if _, err := sqlc.New(tx).LockSchoolShare(ctx, in.School); err != nil {
				return err
			}
			_, err := appcore.AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), reason)
			return err
		}}, func(tx pgx.Tx) (academic.Term, error) {
			t, err := termWriter{Q: sqlc.New(tx)}.CreateTerm(ctx, in.School, academic.Term{Code: b.Code, Name: b.Name, Status: b.Status, StartsOn: b.StartsOn, EndsOn: b.EndsOn})
			if err != nil {
				return t, err
			}
			if qerr := requestDirectory(ctx, a.API, tx, in.School); qerr != nil {
				return t, qerr
			}
			return t, appcore.InsertAudit(ctx, tx, appcore.Current(ctx).ID, appcore.AuditEvent{Action: "catalog.term.create", Kind: "term", Target: t.ID, Reason: reason, After: t, Scope: in.AuthorizationScope()})
		}))
	})
	appcore.Register(a.API, op("PATCH", path+"/{id}", "updateTerm"), admin, func(ctx context.Context, in *patchInput[patchTerm]) (*output[academic.Term], error) {
		b := in.Body
		var result academic.Term
		err := a.Audited(ctx, b.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
			s := termWriter{Q: sqlc.New(tx)}
			t, e := s.LockTerm(ctx, in.School, in.ID)
			if e != nil {
				return appcore.AuditEvent{}, e
			}
			if _, e = appcore.AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), b.Reason); e != nil {
				return appcore.AuditEvent{}, e
			}
			if b.Expected != t.Revision {
				return appcore.AuditEvent{}, appcore.Conflict()
			}
			before := t
			assign(&t.Name, b.Name)
			assign(&t.Code, b.Code)
			assign(&t.Status, b.Status)
			assign(&t.StartsOn, b.StartsOn)
			assign(&t.EndsOn, b.EndsOn)
			result, e = s.UpdateTerm(ctx, t)
			if qerr := requestDirectory(ctx, a.API, tx, in.School); qerr != nil {
				return appcore.AuditEvent{}, qerr
			}
			return appcore.AuditEvent{Action: "catalog.term.update", Kind: "term", Target: t.ID, Before: before, After: result, Scope: in.AuthorizationScope()}, e
		})
		return catalogOutput(result, err)
	})
}
