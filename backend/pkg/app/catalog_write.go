package app

import (
	"context"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/jackc/pgx/v5"
)

type catalogWrite struct {
	api                                  *API
	school, campus, kind, action, reason string
	key                                  string
	exclusive                            bool
	request                              any
	authorize                            func(*catalog.Writer) error
}

type catalogTx struct {
	*catalog.Writer
	before, after any
	target        string
	campus        string
}

func writeCatalog[T any](ctx context.Context, opt catalogWrite, change func(*catalogTx) (T, error)) (*output[T], error) {
	s := currentSession(ctx)
	if opt.school != "" && opt.kind != "school" {
		allowed := slices.ContainsFunc(s.Grants, func(g Grant) bool {
			return g.Permission == catalogManage &&
				(g.School == "*" || g.School == opt.school) &&
				(g.Module == "*" || g.Module == "catalog") &&
				g.GroupID == "*"
		})
		if !allowed {
			return nil, forbidden()
		}
	}
	reason := strings.TrimSpace(opt.reason)
	if !s.IsSuperAdmin && reason == "" {
		return nil, invalid()
	}
	var state catalogTx
	authorize := func(tx pgx.Tx) error {
		var minimum int64
		if opt.kind == "course" {
			settings, e := reviewService(ctx, sqlc.New(tx)).Policy(ctx, opt.school)
			if e != nil {
				return e
			}
			minimum = int64(settings.MinReviews)
		}
		w, err := catalog.NewWriter(ctx, tx, catalog.Options{
			MinimumReviews: minimum,
			School:         opt.school,
			Exclusive:      opt.exclusive,
			Allows:         func(campus string) bool { return s.allows(catalogManage, catalogScope(opt.school, campus)) },
		})
		if err != nil {
			return err
		}
		state = catalogTx{Writer: w, campus: opt.campus}
		if opt.authorize != nil {
			return opt.authorize(w)
		}
		return nil
	}
	action := "catalog." + opt.kind + "." + opt.action
	apply := func(tx pgx.Tx) (T, error) {
		result, err := change(&state)
		if err != nil {
			return result, err
		}
		if state.after == nil {
			state.after = result
		}
		school := opt.school
		if school == "" {
			school = state.target
		}
		return result, insertAudit(ctx, tx, s.ID, auditEvent{
			action: action, kind: opt.kind, target: state.target, scope: catalogScope(school, state.campus),
			before: state.before, after: state.after, reason: reason,
		})
	}
	var result T
	var err error
	if opt.action == "update" {
		err = pgx.BeginFunc(ctx, opt.api.Pool(), func(tx pgx.Tx) error {
			if e := authorize(tx); e != nil {
				return e
			}
			var e error
			result, e = apply(tx)
			return e
		})
	} else {
		result, err = run(ctx, replayOptions{pool: opt.api.Pool(),
			scope: action + ":" + s.ID + ":" + opt.school, key: opt.key, request: opt.request, authorize: authorize,
		}, apply)
	}
	return catalogOutput(result, err)
}

type createInput[T any] struct {
	SchoolPathInput
	Key  string `header:"Idempotency-Key" required:"true"`
	Body T
}

type patchInput[T any] struct {
	SchoolPathInput
	ID   string `path:"id" format:"uuid"`
	Body T
}

type CreateRecord struct {
	ReasonInput
	Name   string `json:"name" minLength:"1" maxLength:"200"`
	Status string `json:"status,omitempty" enum:"active,inactive" default:"active"`
}

func (in CreateRecord) record() catalog.Record {
	return catalog.Record{Name: in.Name, Status: in.Status}
}

type EditRecord struct {
	ReasonInput
	Name   *string `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Status *string `json:"status,omitempty" enum:"active,inactive"`
}

func assign[T any](dest *T, src *T) {
	if src != nil {
		*dest = *src
	}
}

func (in EditRecord) apply(r *catalog.Record) {
	assign(&r.Name, in.Name)
	assign(&r.Status, in.Status)
}

type RevisionInput struct {
	Revision int64 `json:"revision" minimum:"1"`
}
