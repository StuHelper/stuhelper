package resources

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
)

var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Mutation struct {
	Key string `header:"Idempotency-Key" required:"true"`
}
type Edit struct {
	Access string `json:"access,omitempty" enum:"public,restricted" doc:"Defaults to public on creation. Omit to retain the current level on edit."`
	Metadata
	Association
	Assets []string `json:"media_asset_ids" nullable:"false" minItems:"1" maxItems:"20" uniqueItems:"true"`
}
type createInput struct {
	SchoolPath
	Mutation
	Body Edit
}
type editInput struct {
	app.ResourceID
	Mutation
	Body struct {
		Edit
		app.ExpectedRevision
	}
}
type change struct {
	app.ResourceID
	Mutation
	Body app.ExpectedRevision
}
type request struct {
	app.ResourceID
	Mutation
	Body struct {
		Kind     string `json:"kind" enum:"report,delete_request,appeal"`
		Category string `json:"category,omitempty"`
		Reason   string `json:"reason" minLength:"1" maxLength:"500"`
	}
}
type receipt struct {
	ID       string `json:"id"`
	Code     string `json:"short_code"`
	State    string `json:"state"`
	Revision int32  `json:"revision"`
	Task     string `json:"task_id,omitempty"`
}
type target struct {
	receipt
	Association
	uid, sid, school, campus, cid, active, pending, title, description string
}

func lock(ctx context.Context, tx pgx.Tx, id string) (r target, err error) {
	row, err := sqlc.New(tx).LockResource(ctx, id)
	r.ID, r.Code, r.Revision, r.State = row.ID, row.ShortCode, row.Revision, row.State
	r.uid, r.sid, r.school, r.campus = row.UploaderID, row.SchoolID, row.Slug, row.Campus
	r.cid, r.active, r.pending, r.title = row.CampusID, row.ActiveVersionID, row.PendingVersionID, row.Title
	r.description, r.Course, r.Directory, r.Teacher = row.Description, row.CourseID, row.DirectoryID, row.TeacherID
	r.Term = row.TermID
	return
}
func (r target) queue(ctx context.Context, tx pgx.Tx, kind, actor, category, reason string) (receipt, error) {
	var err error
	r.Task, err = moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{Module: "resources", Sid: r.sid, Campus: r.cid, Target: r.ID, Kind: kind, Revision: r.Revision, Reporter: actor, Category: category, Reason: reason, SearchText: r.Code + " " + r.title + " " + r.description})
	if errors.Is(err, moderation.ErrConflict) {
		return receipt{}, app.Conflict()
	}
	return r.receipt, err
}

type rules struct {
	attachment.Limits
	count int
	mode  string
}

func settings(ctx context.Context, q *sqlc.Queries, school string) (rules, error) {
	rows, err := q.Settings(ctx, school)
	if err != nil {
		return rules{}, err
	}
	s, err := app.ResolvePolicies(rows, school, []app.Definition{files, mode, attachment.Enabled, attachment.Groups, attachment.Size})
	if err != nil {
		return rules{}, err
	}
	var r rules
	r.count, _ = app.PolicyValue(s, files)
	r.mode, _ = app.PolicyValue(s, mode)
	r.Enabled, _ = app.PolicyValue(s, attachment.Enabled)
	r.Groups, _ = app.PolicyValue(s, attachment.Groups)
	n, _ := app.PolicyValue(s, attachment.Size)
	r.Max = int64(n) << 20
	if !r.Enabled {
		return r, app.Forbidden()
	}
	return r, nil
}
func save(ctx context.Context, tx pgx.Tx, r target, b Edit) (receipt, error) {
	q := sqlc.New(tx)
	policy, err := settings(ctx, q, r.school)
	if err != nil {
		return receipt{}, err
	}
	if b.Access == "" {
		b.Access = "public"
		if r.ID != "" {
			b.Access, err = q.ResourceEditAccess(ctx, r.ID)
			if err != nil {
				return receipt{}, err
			}
		}
	}
	if err := verifyLicense(ctx, tx, b.Origin, b.UploadLicenseVersion, b.UploadLicenseDigest); err != nil {
		return receipt{}, err
	}
	b.Title = strings.TrimSpace(b.Title)
	if len(b.Assets) == 0 || len(b.Assets) > policy.count || b.Title == "" || b.Origin == "known" && strings.TrimSpace(b.Source) == "" {
		return receipt{}, app.Invalid()
	}
	if b.Tags == nil {
		b.Tags = []string{}
	}
	if b.Attributes == nil {
		b.Attributes = map[string]any{}
	}
	fields, err := app.DecodeRow[[]attributeField](q.LockResourceSchema(ctx, sqlc.LockResourceSchemaParams{Sid: r.sid, Category: b.Category}))
	if err != nil {
		return receipt{}, err
	}
	if !validAttributes(fields, b.Attributes) {
		return receipt{}, app.Invalid()
	}
	var campus string
	campus, err = q.LockResourceCourse(ctx, sqlc.LockResourceCourseParams{
		Sid:       r.sid,
		Course:    b.Course,
		Directory: b.Directory,
		Teacher:   b.Teacher,
		Term:      b.Term,
	})
	if err != nil {
		return receipt{}, err
	}
	if r.ID == "" {
		r.Code, err = number.Insert(ctx, tx, "resources_short_code_key", number.ShortCode, func(sp pgx.Tx, code string) (string, error) {
			var err error
			r.ID, err = sqlc.New(sp).CreateResource(ctx, sqlc.CreateResourceParams{
				Code:      code,
				Sid:       r.sid,
				Campus:    campus,
				Course:    b.Course,
				Teacher:   b.Teacher,
				Term:      b.Term,
				Directory: b.Directory,
				Uid:       r.uid,
				Title:     b.Title,
				Category:  b.Category,
				Origin:    b.Origin,
			})
			return code, err
		})
		if err != nil {
			return receipt{}, err
		}
	} else if r.State != "draft" && r.State != "published" || r.active != "" && r.Association != b.Association {
		return receipt{}, app.Conflict()
	}
	attributes, err := json.Marshal(b.Attributes)
	if err != nil {
		return receipt{}, err
	}
	if r.pending == "" {
		r.pending, err = q.CreateResourceVersion(ctx, sqlc.CreateResourceVersionParams{
			ID:                   r.ID,
			Title:                b.Title,
			Description:          b.Description,
			Tags:                 b.Tags,
			Category:             b.Category,
			Attributes:           attributes,
			Origin:               b.Origin,
			Source:               b.Source,
			Author:               b.Author,
			License:              b.License,
			Access:               b.Access,
			UploadLicenseVersion: b.UploadLicenseVersion,
			UploadLicenseDigest:  b.UploadLicenseDigest,
		})
	} else {
		affected, e := q.UpdateResourceVersion(ctx, sqlc.UpdateResourceVersionParams{
			Title:                b.Title,
			Description:          b.Description,
			Tags:                 b.Tags,
			Category:             b.Category,
			Attributes:           attributes,
			Origin:               b.Origin,
			Source:               b.Source,
			Author:               b.Author,
			License:              b.License,
			Access:               b.Access,
			UploadLicenseVersion: b.UploadLicenseVersion,
			UploadLicenseDigest:  b.UploadLicenseDigest,
			ID:                   r.ID,
		})
		if e != nil {
			return receipt{}, e
		}
		if affected != 1 {
			return receipt{}, app.Conflict()
		}
		err = q.DeleteResourceFiles(ctx, r.pending)
	}
	if err != nil {
		return receipt{}, err
	}
	ids := slices.Clone(b.Assets)
	slices.Sort(ids)
	for _, id := range ids {
		if !uuidPattern.MatchString(id) {
			return receipt{}, app.Invalid()
		}
		row, err := q.LockResourceAsset(ctx, sqlc.LockResourceAssetParams{ID: id, Uid: r.uid, Target: r.ID})
		name, mime, size := row.Filename, row.MimeType, row.SizeBytes
		if err != nil {
			return receipt{}, err
		}
		if !meetsProtection(b.Access, row.ProtectionClass, row.Encrypted) || size > policy.Max || !policy.Allows(mime, name) {
			return receipt{}, app.Invalid()
		}
		if err = q.ActivateResourceAsset(ctx, sqlc.ActivateResourceAssetParams{Target: r.ID, ID: id}); err != nil {
			return receipt{}, err
		}
		if err = q.BindResourceFile(ctx, sqlc.BindResourceFileParams{Version: r.pending, Asset: id, Name: name, SortOrder: int32(slices.Index(b.Assets, id))}); err != nil {
			return receipt{}, err
		}
	}
	if err = attachment.Release(ctx, tx, r.uid, "resources", r.ID); err != nil {
		return receipt{}, err
	}
	saved, err := q.SaveResource(ctx, sqlc.SaveResourceParams{
		Pending:   r.pending,
		Access:    b.Access,
		Revision:  r.Revision + 1,
		Course:    b.Course,
		Teacher:   b.Teacher,
		Term:      b.Term,
		Directory: b.Directory,
		Campus:    campus,
		Title:     b.Title,
		Category:  b.Category,
		ID:        r.ID,
	})
	r.State, r.Revision = saved.State, saved.Revision
	return r.receipt, err
}
func modify(ctx context.Context, a *app.API, action, id, key string, expected int32, body any, fn func(pgx.Tx, target) (receipt, error)) (*out[receipt], error) {
	uid := app.Current(ctx).ID
	var r target
	return reply(app.RunAuthorized(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: "resources." + action + ":" + uid, Key: key, Request: body, Authorize: func(tx pgx.Tx) error {
		policy := app.UserActiveOnly
		if action == "withdraw" || action == "delete" {
			policy = app.UserAllowClosing
		}
		if err := app.LockUserInTx(ctx, tx, uid, policy); err != nil {
			return err
		}
		if action == "edit" {
			// Catalog moves lock the school before the course and its resources.
			if err := sqlc.New(tx).LockResourceSchool(ctx, id); err != nil {
				return err
			}
		}
		var err error
		r, err = lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if action != "request" && uid != r.uid {
			return app.Forbidden()
		}
		if req, ok := body.(*request); ok && req.Body.Kind == "report" {
			// Rights holders can file IP complaints without campus affiliation.
			switch req.Body.Category {
			case "copyright", "other_ip":
			default:
				if prob := a.CheckEligibility(ctx, app.EligibilityInput{Action: "report", School: r.school, Principal: app.Current(ctx), Operation: "requestResource"}); prob != nil {
					return prob
				}
			}
		}
		if prob := a.CheckGuardScope(ctx, action+"Resource", r.school); prob != nil {
			return prob
		}
		return nil
	}}, func(tx pgx.Tx) (receipt, error) {
		if expected != 0 && expected != r.Revision {
			return receipt{}, app.Conflict()
		}
		return fn(tx, r)
	}))
}
func removeDraft(ctx context.Context, tx pgx.Tx, id string) error {
	q := sqlc.New(tx)
	if err := q.DeleteDraftFiles(ctx, id); err != nil {
		return err
	}
	if err := q.RemoveDraftVersions(ctx, id); err != nil {
		return err
	}
	return q.ClearResourceDraft(ctx, id)
}
func withdraw(ctx context.Context, tx pgx.Tx, r target) (receipt, error) {
	q := sqlc.New(tx)
	var pendingState string
	if r.pending != "" {
		var err error
		pendingState, err = q.ResourcePendingState(ctx, r.pending)
		if err != nil {
			return receipt{}, err
		}
	}
	if pendingState == "pending" {
		if err := q.ReopenResourceVersion(ctx, r.pending); err != nil {
			return receipt{}, err
		}
		if r.active == "" {
			r.State = "draft"
		}
		if err := q.SetResourceState(ctx, sqlc.SetResourceStateParams{State: r.State, ID: r.ID}); err != nil {
			return receipt{}, err
		}
	} else {
		// An unsent draft does not supersede the public withdrawal; discard it so
		// pending_version_id and draft-only assets are not permanently orphaned.
		r.State = "withdrawn"
		if r.pending != "" {
			if err := q.DeleteResourceVersionFiles(ctx, r.pending); err != nil {
				return receipt{}, err
			}
			if err := q.RemoveDraftVersion(ctx, r.pending); err != nil {
				return receipt{}, err
			}
			if err := q.WithdrawResourceWithDraft(ctx, r.ID); err != nil {
				return receipt{}, err
			}
			if err := attachment.Release(ctx, tx, r.uid, "resources", r.ID); err != nil {
				return receipt{}, err
			}
		} else if err := q.SetResourceState(ctx, sqlc.SetResourceStateParams{State: r.State, ID: r.ID}); err != nil {
			return receipt{}, err
		}
	}
	r.Revision++
	if r.State == "published" {
		return r.receipt, q.FailResourceEditTasks(ctx, sqlc.FailResourceEditTasksParams{ID: r.ID})
	}
	return r.receipt, q.FailResourceTasks(ctx, sqlc.FailResourceTasksParams{ID: r.ID})
}

func (e *Extension) writes(a *app.API) {
	app.Register(a, op("POST", schoolPath, "createResource"), write, func(ctx context.Context, i *createInput) (*out[receipt], error) {
		if prob := a.CheckEligibility(ctx, app.EligibilityInput{
			Action:    "resources.upload",
			School:    i.School,
			Principal: app.Current(ctx),
			Operation: "createResource",
		}); prob != nil {
			return nil, prob
		}
		uid := app.Current(ctx).ID
		opts := app.UserReplay(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: "resources.create:" + uid, Key: i.Key, Request: i}, app.UserActiveOnly)
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (receipt, error) {
			r := target{uid: uid, school: i.School}
			var err error
			r.sid, err = sqlc.New(tx).LockActiveResourceSchool(ctx, i.School)
			if err != nil {
				return receipt{}, err
			}
			return save(ctx, tx, r, i.Body)
		}))
	})
	app.Register(a, op("PUT", base+"/{id}", "editResource"), write, func(ctx context.Context, i *editInput) (*out[receipt], error) {
		return modify(ctx, a, "edit", i.ID, i.Key, i.Body.Expected, i, func(tx pgx.Tx, r target) (receipt, error) { return save(ctx, tx, r, i.Body.Edit) })
	})
	for _, action := range []string{"submit", "withdraw", "delete"} {
		method, path := "POST", base+"/{id}/"+action
		if action == "delete" {
			method = "DELETE"
			path = base + "/{id}"
		}
		app.Register(a, op(method, path, action+"Resource"), write, func(ctx context.Context, i *change) (*out[receipt], error) {
			return modify(ctx, a, action, i.ID, i.Key, i.Body.Expected, i, func(tx pgx.Tx, r target) (receipt, error) {
				if action == "submit" {
					if prob := a.CheckEligibility(ctx, app.EligibilityInput{
						Action:    "resources.upload",
						School:    r.school,
						Principal: app.Current(ctx),
						Operation: "submitResource",
					}); prob != nil {
						return receipt{}, prob
					}
					res, err := submit(ctx, tx, r)
					if err == nil && res.State == "published" && r.State != "published" {
						err = a.NotifyContentLifecycle(ctx, tx, app.ContentLifecycleEvent{
							Module:     "resources",
							Action:     "published",
							SchoolID:   r.sid,
							TargetKind: "resource",
							TargetID:   r.ID,
							AuthorID:   r.uid,
						})
					}
					return res, err
				}
				if action == "delete" {
					if r.State != "draft" || r.active != "" {
						return receipt{}, app.Conflict()
					}
					if err := removeDraft(ctx, tx, r.ID); err != nil {
						return receipt{}, err
					}
					if err := attachment.Release(ctx, tx, r.uid, "resources", r.ID); err != nil {
						return receipt{}, err
					}
					r.State = "removed"
				} else {
					if r.State != "pending" && r.State != "published" {
						return receipt{}, app.Conflict()
					}
					oldState := r.State
					res, err := withdraw(ctx, tx, r)
					if err == nil && res.State == "withdrawn" && oldState != "withdrawn" {
						err = a.NotifyContentLifecycle(ctx, tx, app.ContentLifecycleEvent{
							Module:     "resources",
							Action:     "withdrawn",
							SchoolID:   r.sid,
							TargetKind: "resource",
							TargetID:   r.ID,
							AuthorID:   r.uid,
						})
					}
					return res, err
				}
				r.Revision++
				return r.receipt, failPending(ctx, tx, r.ID, "")
			})
		})
	}
	app.Register(a, op("POST", base+"/{id}/requests", "requestResource"), write, func(ctx context.Context, i *request) (*out[receipt], error) {
		return modify(ctx, a, "request", i.ID, i.Key, 0, i, func(tx pgx.Tx, r target) (receipt, error) {
			b := i.Body
			uid := app.Current(ctx).ID
			if b.Category != "" && moderation.CategoryCode(b.Category) == "" || strings.TrimSpace(b.Reason) == "" {
				return receipt{}, app.Invalid()
			}
			if b.Kind == "report" {
				if moderation.CategoryCode(b.Category) == "" {
					return receipt{}, app.Invalid()
				}
				if r.State != "published" {
					return receipt{}, app.NotFound()
				}
			} else if uid != r.uid || b.Kind == "appeal" && r.State != "hidden" && r.State != "removed" || b.Kind == "delete_request" && r.State != "published" {
				return receipt{}, app.Forbidden()
			}
			return r.queue(ctx, tx, "resource_"+b.Kind, uid, b.Category, b.Reason)
		})
	})
	e.moderate(a)
}
