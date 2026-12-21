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
	api                                  *routes
	school, campus, kind, action, reason string
	key                                  string
	exclusive                            bool
	request                              any
	authorize                            func(*catalog.Writer) error
}

type catalogTx struct {
	*catalog.Writer
	before, after any
	recheck       func() error
	target        string
	campus        string
}

func writeCatalog[T any](ctx context.Context, opt catalogWrite, change func(*catalogTx) (T, error)) (*output[T], error) {
	s := CurrentSession(ctx)
	if opt.school != "" && opt.kind != "school" {
		allowed := slices.ContainsFunc(s.Grants, func(g Grant) bool {
			return g.Permission == catalogManage &&
				(g.School == "*" || g.School == opt.school) &&
				(g.Module == "*" || g.Module == "catalog") &&
				g.GroupID == "*"
		})
		if !allowed {
			return nil, Forbidden()
		}
	}
	reason := strings.TrimSpace(opt.reason)
	if !s.IsSuperAdmin && reason == "" {
		return nil, Invalid()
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
		// A merge may wait on the second row after resolving the first campus.
		// Check all affected scopes again after the pair is locked, even on replay.
		var campuses []string
		w, err := catalog.NewWriter(ctx, tx, catalog.Options{
			MinimumReviews: minimum, Move: opt.api.MoveCatalog,
			School:    opt.school,
			Exclusive: opt.exclusive,
			Allows: func(campus string) error {
				campuses = append(campuses, campus)
				_, err := AuthorizeInTx(ctx, tx, catalogManage, catalogScope(opt.school, campus), reason)
				return err
			},
		})
		if err != nil {
			return err
		}
		state = catalogTx{Writer: w, campus: opt.campus}
		if opt.kind == "school" {
			_, err = AuthorizeInTx(ctx, tx, "catalog.schools.manage", GlobalScope, reason)
			return err
		}
		if opt.kind != "course" && opt.kind != "teacher" {
			state.recheck = func() error {
				_, err := AuthorizeInTx(ctx, tx, catalogManage, catalogScope(opt.school, ""), reason)
				return err
			}
			if opt.action == "create" {
				return state.recheck()
			}
		}
		if opt.authorize != nil {
			if err := opt.authorize(w); err != nil {
				return err
			}
			if opt.action == "merge" {
				actor, err := SessionInTx(ctx, tx, reason)
				if err != nil {
					return err
				}
				for _, campus := range campuses {
					if !actor.Allows(catalogManage, catalogScope(opt.school, campus)) {
						return Forbidden()
					}
				}
			}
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
		return result, InsertAudit(ctx, tx, s.ID, AuditEvent{
			Action: action, Kind: opt.kind, Target: state.target, Scope: catalogScope(school, state.campus),
			Before: state.before, After: state.after, Reason: reason,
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
		result, err = RunAuthorized(ctx, ReplayOptions{Pool: opt.api.Pool(),
			Scope: action + ":" + s.ID + ":" + opt.school, Key: opt.key, Request: opt.request, Authorize: authorize,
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
