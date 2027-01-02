package catalog

import (
	"context"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type catalogWrite struct {
	api                                  *routes
	school, campus, kind, action, reason string
	key                                  string
	exclusive                            bool
	request                              any
	authorize                            func(*Writer) error
}

type catalogTx struct {
	*Writer
	before, after any
	recheck       func() error
	target        string
	campus        string
}

func writeCatalog[T any](ctx context.Context, opt catalogWrite, change func(*catalogTx) (T, error)) (*output[T], error) {
	s := appcore.CurrentSession(ctx)
	if opt.school != "" && opt.kind != "school" {
		allowed := slices.ContainsFunc(s.Grants, func(g appcore.Grant) bool {
			return g.Permission == catalogManage &&
				(g.School == "*" || g.School == opt.school) &&
				(g.Module == "*" || g.Module == "catalog") &&
				g.GroupID == "*"
		})
		if !allowed {
			return nil, appcore.Forbidden()
		}
	}
	reason := strings.TrimSpace(opt.reason)
	if !s.IsSuperAdmin && reason == "" {
		return nil, appcore.Invalid()
	}
	var state catalogTx
	authorize := func(tx pgx.Tx) error {
		var minimum academic.Recommendation
		if opt.kind == "course" {
			count, e := opt.api.Recommendation(ctx, sqlc.New(tx), opt.school)
			if e != nil {
				return e
			}
			minimum = count
		}
		// Keep both scopes even when the audit event spans multiple campuses.
		var campuses []string
		w, err := NewWriter(ctx, tx, Options{
			Recommendation: minimum, Move: opt.api.API.MoveCatalog,
			School:    opt.school,
			Exclusive: opt.exclusive,
			Allows: func(campus string) error {
				if !slices.Contains(campuses, campus) {
					campuses = append(campuses, campus)
				}
				_, err := appcore.AuthorizeInTx(ctx, tx, catalogManage, catalogScope(opt.school, campus), reason)
				return err
			},
		})
		if err != nil {
			return err
		}
		state = catalogTx{Writer: w, campus: opt.campus}
		if opt.kind == "school" {
			_, err = appcore.AuthorizeInTx(ctx, tx, "catalog.schools.manage", appcore.GlobalScope, reason)
			return err
		}
		if opt.kind == "course" || opt.kind == "teacher" {
			state.recheck = func() error {
				if len(campuses) == 0 {
					return appcore.Forbidden()
				}
				actor, err := appcore.AuthorizeInTx(ctx, tx, catalogManage, catalogScope(opt.school, campuses[0]), reason)
				if err != nil {
					return err
				}
				for _, campus := range campuses[1:] {
					if !actor.Allows(catalogManage, catalogScope(opt.school, campus)) {
						return appcore.Forbidden()
					}
				}
				return nil
			}
		} else {
			state.recheck = func() error {
				_, err := appcore.AuthorizeInTx(ctx, tx, catalogManage, catalogScope(opt.school, ""), reason)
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
				// Replays also wait for the pair, but skip apply.
				return state.recheck()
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
		// Cross-domain moves or FK checks may have waited on content, stats, taxonomy or task locks.
		if opt.kind == "course" || opt.kind == "teacher" {
			if err := state.recheck(); err != nil {
				return result, err
			}
		}
		if opt.kind != "directory" && opt.school != "" {
			if err = requestDirectory(ctx, opt.api.API, tx, opt.school); err != nil {
				return result, err
			}
		}
		if state.after == nil {
			state.after = result
		}
		school := opt.school
		if school == "" {
			school = state.target
		}
		return result, appcore.InsertAudit(ctx, tx, s.ID, appcore.AuditEvent{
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
		result, err = appcore.RunAuthorized(ctx, appcore.ReplayOptions{Pool: opt.api.Pool(),
			Scope: action + ":" + s.ID + ":" + opt.school, Key: opt.key, Request: opt.request, Authorize: authorize,
		}, apply)
	}
	return catalogOutput(result, err)
}

type createInput[T any] struct {
	SchoolPathInput
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body T
}

type patchInput[T any] struct {
	SchoolPathInput
	ID   string `path:"id" format:"uuid"`
	Body T
}

type CreateRecord struct {
	appcore.ReasonInput
	Name   string `json:"name" minLength:"1" maxLength:"200"`
	Status string `json:"status,omitempty" enum:"active,inactive" default:"active"`
}

func (in CreateRecord) record() Record {
	return Record{Name: in.Name, Status: in.Status}
}

type EditRecord struct {
	appcore.ReasonInput
	Name   *string `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Status *string `json:"status,omitempty" enum:"active,inactive"`
}

func assign[T any](dest *T, src *T) {
	if src != nil {
		*dest = *src
	}
}

func (in EditRecord) apply(r *Record) {
	assign(&r.Name, in.Name)
	assign(&r.Status, in.Status)
}

type RevisionInput struct {
	Revision int64 `json:"revision" minimum:"1"`
}
