package resources

import (
	"context"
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
	err = tx.QueryRow(ctx, `SELECT r.id::text,r.short_code,r.revision,r.state,r.uploader_id::text,r.school_id::text,s.slug,coalesce(p.slug,''),coalesce(r.campus_id::text,''),
 coalesce(r.active_version_id::text,''),coalesce(r.pending_version_id::text,''),r.title,r.description,r.course_id::text,coalesce(r.directory_id::text,''),coalesce(r.teacher_id::text,''),coalesce(r.term_id::text,'')
 FROM core.resources r JOIN core.schools s ON s.id=r.school_id LEFT JOIN core.campuses p ON p.id=r.campus_id WHERE r.id=$1 FOR UPDATE OF r`, id).Scan(&r.ID, &r.Code, &r.Revision, &r.State, &r.uid, &r.sid, &r.school, &r.campus, &r.cid, &r.active, &r.pending, &r.title, &r.description, &r.Course, &r.Directory, &r.Teacher, &r.Term)
	return
}
func (r target) queue(ctx context.Context, tx pgx.Tx, kind, actor, category, reason string) (receipt, error) {
	var err error
	r.Task, err = moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{Module: "resources", Sid: r.sid, Campus: r.cid, Target: r.ID, Kind: kind, Revision: r.Revision, Reporter: actor, Category: category, Reason: reason, SearchText: r.Code + " " + r.title + " " + r.description})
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
	policy, err := settings(ctx, sqlc.New(tx), r.school)
	if err != nil {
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
	var fields []attributeField
	err = tx.QueryRow(ctx, "SELECT fields_schema FROM core.resource_categories WHERE school_id=$1 AND id=$2 AND status='active' FOR SHARE", r.sid, b.Category).Scan(&fields)
	if err != nil {
		return receipt{}, err
	}
	if !validAttributes(fields, b.Attributes) {
		return receipt{}, app.Invalid()
	}
	var campus string
	err = tx.QueryRow(ctx, `SELECT coalesce(c.campus_id::text,'') FROM core.courses c WHERE c.school_id=$1 AND c.id=$2 AND c.status='active'
 AND ($3='' OR EXISTS(SELECT FROM core.resource_directories WHERE course_id=c.id AND id=nullif($3,'')::uuid AND status='active'))
 AND ($4='' OR EXISTS(SELECT FROM core.teachers WHERE school_id=c.school_id AND id=nullif($4,'')::uuid AND status='active'))
 AND ($5='' OR EXISTS(SELECT FROM core.terms WHERE school_id=c.school_id AND id=nullif($5,'')::uuid AND status='active')) FOR SHARE`, r.sid, b.Course, b.Directory, b.Teacher, b.Term).Scan(&campus)
	if err != nil {
		return receipt{}, err
	}
	if r.ID == "" {
		r.Code, err = number.Insert(ctx, tx, "resources_short_code_key", number.ShortCode, func(sp pgx.Tx, code string) (string, error) {
			err := sp.QueryRow(ctx, `INSERT INTO core.resources(short_code,school_id,campus_id,course_id,teacher_id,term_id,directory_id,uploader_id,title,category_id,origin_kind)
 VALUES($1,$2,nullif($3,'')::uuid,$4,nullif($5,'')::uuid,nullif($6,'')::uuid,nullif($7,'')::uuid,$8,$9,$10,$11) RETURNING id::text`, code, r.sid, campus, b.Course, b.Teacher, b.Term, b.Directory, r.uid, b.Title, b.Category, b.Origin).Scan(&r.ID)
			return code, err
		})
		if err != nil {
			return receipt{}, err
		}
	} else if r.State != "draft" && r.State != "published" || r.active != "" && r.Association != b.Association {
		return receipt{}, app.Conflict()
	}
	args := []any{r.ID, b.Title, b.Description, b.Tags, b.Category, b.Attributes, b.Origin, b.Source, b.Author, b.License}
	if r.pending == "" {
		err = tx.QueryRow(ctx, `INSERT INTO core.resource_versions(resource_id,version_no,title,description,tags,category_id,attributes,origin_kind,origin_source,origin_author,origin_license)
 SELECT $1,coalesce(max(version_no),0)+1,$2,$3,$4,$5,$6,$7,$8,$9,$10 FROM core.resource_versions WHERE resource_id=$1 RETURNING id::text`, args...).Scan(&r.pending)
	} else {
		tag, e := tx.Exec(ctx, `UPDATE core.resource_versions SET title=$2,description=$3,tags=$4,category_id=$5,attributes=$6,origin_kind=$7,origin_source=$8,origin_author=$9,origin_license=$10 WHERE resource_id=$1 AND state='draft'`, args...)
		if e != nil {
			return receipt{}, e
		}
		if tag.RowsAffected() != 1 {
			return receipt{}, app.Conflict()
		}
		_, err = tx.Exec(ctx, "DELETE FROM core.resource_files WHERE version_id=$1", r.pending)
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
		var name, mime string
		var size int64
		err = tx.QueryRow(ctx, `SELECT filename,mime_type,size_bytes FROM core.media_assets WHERE id=$1::uuid AND owner_id=$2 AND purpose='resource_file'
 AND (state='staging' OR (state='active' AND module='resources' AND target_id=$3)) FOR UPDATE`, id, r.uid, r.ID).Scan(&name, &mime, &size)
		if err != nil {
			return receipt{}, err
		}
		if size > policy.Max || !policy.Allows(mime, name) {
			return receipt{}, app.Invalid()
		}
		if _, err = tx.Exec(ctx, "UPDATE core.media_assets SET state='active',module='resources',target_id=$2,updated_at=now() WHERE id=$1", id, r.ID); err != nil {
			return receipt{}, err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO core.resource_files(version_id,media_asset_id,display_name,sort_order) VALUES($1,$2,$3,$4)", r.pending, id, name, slices.Index(b.Assets, id)); err != nil {
			return receipt{}, err
		}
	}
	if err = attachment.Release(ctx, tx, r.uid, "resources", r.ID); err != nil {
		return receipt{}, err
	}
	err = tx.QueryRow(ctx, `UPDATE core.resources SET pending_version_id=$2,revision=$3,updated_at=now(),course_id=$4,teacher_id=nullif($5,'')::uuid,term_id=nullif($6,'')::uuid,directory_id=nullif($7,'')::uuid,
 campus_id=CASE WHEN active_version_id IS NULL THEN nullif($8,'')::uuid ELSE campus_id END,
 title=CASE WHEN active_version_id IS NULL THEN $9 ELSE title END,category_id=CASE WHEN active_version_id IS NULL THEN $10 ELSE category_id END
 WHERE id=$1 RETURNING state,revision`, r.ID, r.pending, r.Revision+1, b.Course, b.Teacher, b.Term, b.Directory, campus, b.Title, b.Category).Scan(&r.State, &r.Revision)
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
			if _, err := tx.Exec(ctx, `SELECT s.id FROM core.schools s JOIN core.resources r ON r.school_id=s.id
 WHERE r.id=$1 FOR SHARE OF s`, id); err != nil {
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
		return nil
	}}, func(tx pgx.Tx) (receipt, error) {
		if expected != 0 && expected != r.Revision {
			return receipt{}, app.Conflict()
		}
		return fn(tx, r)
	}))
}
func removeDraft(ctx context.Context, tx pgx.Tx, id string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM core.resource_files f USING core.resource_versions v WHERE f.version_id=v.id AND v.resource_id=$1 AND v.state IN ('draft','pending','rejected')`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE core.resource_versions SET state='removed',title='-',description='',tags='{}',attributes='{}',origin_author='',origin_license='',origin_source='' WHERE resource_id=$1 AND state IN ('draft','pending','rejected')`, id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE core.resources SET pending_version_id=NULL,revision=revision+1,updated_at=now(),title=CASE WHEN active_version_id IS NULL THEN '-' ELSE title END,state=CASE WHEN active_version_id IS NULL THEN 'removed' ELSE state END WHERE id=$1`, id)
	return err
}
func (e *Extension) writes(a *app.API) {
	app.Register(a, op("POST", schoolPath, "createResource"), write, func(ctx context.Context, i *createInput) (*out[receipt], error) {
		uid := app.Current(ctx).ID
		opts := app.UserReplay(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: "resources.create:" + uid, Key: i.Key, Request: i}, app.UserActiveOnly)
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (receipt, error) {
			r := target{uid: uid, school: i.School}
			err := tx.QueryRow(ctx, "SELECT id::text FROM core.schools WHERE slug=$1 AND status='active' FOR SHARE", i.School).Scan(&r.sid)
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
					return submit(ctx, tx, r)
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
					if r.pending != "" {
						if _, err := tx.Exec(ctx, "UPDATE core.resource_versions SET state='draft' WHERE id=$1", r.pending); err != nil {
							return receipt{}, err
						}
						if r.active == "" {
							r.State = "draft"
						}
					} else {
						r.State = "withdrawn"
					}
					if _, err := tx.Exec(ctx, "UPDATE core.resources SET state=$2,revision=revision+1,updated_at=now() WHERE id=$1", r.ID, r.State); err != nil {
						return receipt{}, err
					}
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
