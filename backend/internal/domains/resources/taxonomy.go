package resources

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The directory already exists and is locked. An extension may still
// reference it even when core has no children or resources in it.
func directoryDeleteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return app.Conflict()
	}
	return err
}

type attributeField struct {
	Key        string            `json:"key" pattern:"^[a-z][a-z0-9_]{0,39}$"`
	Type       string            `json:"type" enum:"text,integer,choice"`
	Names      map[string]string `json:"names"`
	Choices    []string          `json:"choices,omitempty" nullable:"false"`
	Filterable bool              `json:"filterable,omitempty"`
	Groupable  bool              `json:"groupable,omitempty"`
}
type TaxonomyItem struct {
	ID       string            `json:"id,omitempty"`
	Slug     string            `json:"slug,omitempty"`
	Names    map[string]string `json:"names"`
	Fields   []attributeField  `json:"fields_schema,omitempty" maxItems:"30"`
	Group    string            `json:"group_by_field,omitempty"`
	Course   string            `json:"course_id,omitempty" format:"uuid"`
	Parent   string            `json:"parent_id,omitempty" format:"uuid"`
	Sort     int32             `json:"sort_order,omitempty" minimum:"-1000000" maximum:"1000000"`
	Status   string            `json:"status" enum:"active,inactive"`
	Revision int32             `json:"revision,omitempty"`
}
type courseOptions struct {
	SchoolPath
	Q     string `query:"q" maxLength:"128"`
	ID    string `query:"id" format:"uuid"`
	Limit int    `query:"limit" default:"30" minimum:"1" maximum:"50"`
}
type directoryOptions struct {
	SchoolPath
	Course string `query:"course_id" format:"uuid" required:"true"`
}
type resourceCourse struct {
	ID         string `json:"id"`
	ShortCode  string `json:"short_code"`
	CourseCode string `json:"course_code"`
	Name       string `json:"name"`
}
type uploadLicense struct {
	app.EffectiveLegalVersion
	Path string `json:"path"`
}

type meta struct {
	UploadLicense *uploadLicense `json:"upload_license,omitempty"`
	Categories    []TaxonomyItem `json:"categories" nullable:"false"`
	MaxFiles      int            `json:"max_files"`
	MaxBytes      int64          `json:"max_bytes"`
	Enabled       bool           `json:"upload_enabled"`
}

var slug = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)

func validSchema(t TaxonomyItem, dir bool) bool {
	if strings.TrimSpace(t.Names["zh-CN"]) == "" {
		return false
	}
	if dir {
		return t.Course != ""
	}
	if !slug.MatchString(t.Slug) {
		return false
	}
	found := t.Group == ""
	keys := map[string]bool{}
	for _, f := range t.Fields {
		if keys[f.Key] || f.Names["zh-CN"] == "" || f.Type == "choice" && len(f.Choices) == 0 {
			return false
		}
		if f.Key == t.Group && f.Groupable {
			found = true
		}
		keys[f.Key] = true
	}
	return found
}
func validAttributes(schema []attributeField, attrs map[string]any) bool {
	n := 0
	for _, f := range schema {
		v, ok := attrs[f.Key]
		if !ok {
			continue
		}
		n++
		switch f.Type {
		case "text", "choice":
			s, ok := v.(string)
			if !ok || len(s) > 500 || f.Type == "choice" && !slices.Contains(f.Choices, s) {
				return false
			}
		case "integer":
			x, ok := v.(float64)
			if !ok || math.Trunc(x) != x || math.Abs(x) > 1e12 {
				return false
			}
		default:
			return false
		}
	}
	return n == len(attrs)
}

// These values also namespace the persisted idempotency keys.
const cats = "core.resource_categories"
const dirs = "core.resource_directories"

func taxonomyList(ctx context.Context, q *sqlc.Queries, table, school, course string, all bool) ([]TaxonomyItem, error) {
	if table == dirs {
		return app.DecodeRows[TaxonomyItem](q.ListResourceDirectories(ctx, sqlc.ListResourceDirectoriesParams{School: school, IncludeInactive: all, Course: course}))
	}
	return app.DecodeRows[TaxonomyItem](q.ListResourceCategories(ctx, sqlc.ListResourceCategoriesParams{School: school, IncludeInactive: all}))
}

type TaxWrite struct {
	SchoolPath
	Key  string `header:"Idempotency-Key" required:"true"`
	Body struct {
		TaxonomyItem
		app.ReasonInput
	}
}
type taxUpdate struct {
	app.ResourceID
	TaxWrite
}
type taxDelete struct {
	SchoolPath
	app.ResourceID
	Key  string `header:"Idempotency-Key" required:"true"`
	Body struct {
		app.ExpectedRevision
		app.ReasonInput
	}
}

// CurrentCapabilities keeps non-original uploads and browsing available while
// the optional publication slot is empty. Only an effective version is offered.
func CurrentCapabilities(ctx context.Context, a *app.API, school string) (meta, error) {
	var m meta
	var err error
	if m.Categories, err = taxonomyList(ctx, a.Queries(), cats, school, "", false); err != nil {
		return m, err
	}
	limits, err := attachment.Policy(ctx, a, school, "resource_file")
	if err != nil {
		return m, err
	}
	m.MaxBytes, m.Enabled = limits.Max, limits.Enabled
	snapshot, err := a.Store().Snapshot(ctx, school, files)
	if err != nil {
		return m, err
	}
	m.MaxFiles, _ = app.PolicyValue(snapshot, files)
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		doc, err := app.ResolveLegalDocument(ctx, sqlc.New(tx), "", "upload-license")
		if err != nil || doc.Version == "" {
			return err
		}
		v, err := app.ResolveLegalVersion(ctx, tx, "upload-license")
		if err != nil {
			return err
		}
		m.UploadLicense = &uploadLicense{EffectiveLegalVersion: v, Path: "/api/v1/legal/documents/upload-license/versions/" + v.Version}
		return nil
	})
	return m, err
}

func (*Extension) taxonomy(a *app.API) {
	app.Register(a, op("GET", schoolPath+"/meta", "resourceMeta"), read, func(ctx context.Context, i *SchoolPath) (*out[meta], error) {
		return reply(CurrentCapabilities(ctx, a, i.School))
	})
	discover := read
	discover.Guard, discover.EligibilityAction = app.Protected, "resources.discover"
	app.Register(a, op("GET", schoolPath+"/directories", "listPublicResourceDirectories"), discover, func(ctx context.Context, i *directoryOptions) (*out[[]TaxonomyItem], error) {
		return reply(taxonomyList(ctx, a.Queries(), dirs, i.School, i.Course, false))
	})
	const adminTaxonomy = "/api/v1/admin/schools/{school}/resource-"
	options := app.AdminPolicy(manage, app.ScopeScoped)
	options.Cache = app.CachePrivateETag
	app.Register(a, op("GET", adminTaxonomy+"directories", "listResourceDirectories"), options, func(ctx context.Context, i *directoryOptions) (*out[[]TaxonomyItem], error) {
		return reply(taxonomyList(ctx, a.Queries(), dirs, i.School, i.Course, true))
	})
	app.Register(a, op("GET", adminTaxonomy+"categories", "listResourceCategories"), options, func(ctx context.Context, i *SchoolPath) (*out[[]TaxonomyItem], error) {
		return reply(taxonomyList(ctx, a.Queries(), cats, i.School, "", true))
	})
	app.Register(a, op("GET", adminTaxonomy+"courses", "listResourceCourses"), options, func(ctx context.Context, i *courseOptions) (*out[[]resourceCourse], error) {
		words := strings.Fields(i.Q)
		rows, err := a.Queries().ListResourceCourses(ctx, sqlc.ListResourceCoursesParams{
			School:   i.School,
			ID:       i.ID,
			Words:    words,
			Phrase:   strings.Join(words, " "),
			PageSize: int32(i.Limit),
		})
		if err != nil {
			return nil, err
		}
		items := make([]resourceCourse, len(rows))
		for j, row := range rows {
			items[j] = resourceCourse(row)
		}
		return reply(items, nil)
	})
	for _, table := range []string{cats, dirs} {
		name := "Categories"
		if table == dirs {
			name = "Directories"
		}
		path := adminTaxonomy + strings.ToLower(name)
		p := options
		p.Cache = app.CacheNoStore
		save := func(ctx context.Context, i *TaxWrite, id string, remove bool) (*out[TaxonomyItem], error) {
			b := i.Body
			v := b.TaxonomyItem
			v.ID = id
			uid := app.Current(ctx).ID
			if !remove && !validSchema(v, table == dirs) {
				return nil, app.Invalid()
			}
			sc := i.AuthorizationScope()
			var sid string
			return reply(app.RunAuthorized(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: table + ":" + uid + ":" + i.School, Key: i.Key, Request: []any{v, b.Reason, remove}, Authorize: func(tx pgx.Tx) error {
				var err error
				sid, err = sqlc.New(tx).LockTaxonomySchool(ctx, i.School)
				if err != nil {
					return err
				}
				_, err = app.AuthorizeInTx(ctx, tx, manage, sc, b.Reason)
				return err
			}}, func(tx pgx.Tx) (TaxonomyItem, error) {
				action := "create"
				var before *TaxonomyItem
				var err error
				if id != "" {
					action = "update"
					var data []byte
					if table == cats {
						data, err = sqlc.New(tx).LockResourceCategory(ctx, sqlc.LockResourceCategoryParams{Sid: sid, ID: id})
					} else {
						data, err = sqlc.New(tx).LockResourceDirectory(ctx, sqlc.LockResourceDirectoryParams{Sid: sid, ID: id})
					}
					if err != nil {
						return v, err
					}
					before = &TaxonomyItem{}
					if err = json.Unmarshal(data, before); err != nil {
						return v, err
					}
					if before.Revision != v.Revision {
						return v, app.Conflict()
					}
				}
				switch {
				case remove:
					action = "delete"
					v = *before
					used, checkErr := sqlc.New(tx).ResourceDirectoryUsed(ctx, id)
					if checkErr != nil {
						return v, checkErr
					}
					if used {
						return v, app.Conflict()
					}
					err = directoryDeleteError(sqlc.New(tx).DeleteResourceDirectory(ctx, id))
				case table == cats:
					if v.Fields == nil {
						v.Fields = []attributeField{}
					}
					names, e := json.Marshal(v.Names)
					if e != nil {
						return v, e
					}
					fields, e := json.Marshal(v.Fields)
					if e != nil {
						return v, e
					}
					if id == "" {
						row, e := sqlc.New(tx).CreateResourceCategory(ctx, sqlc.CreateResourceCategoryParams{
							Sid:        sid,
							Slug:       v.Slug,
							Names:      names,
							Fields:     fields,
							GroupField: v.Group,
							SortOrder:  int64(v.Sort),
							Status:     v.Status,
						})
						v.ID, v.Revision, err = row.ID, row.Revision, e
					} else {
						row, e := sqlc.New(tx).UpdateResourceCategory(ctx, sqlc.UpdateResourceCategoryParams{
							Slug:       v.Slug,
							Names:      names,
							Fields:     fields,
							GroupField: v.Group,
							SortOrder:  int64(v.Sort),
							Status:     v.Status,
							Sid:        sid,
							ID:         id,
						})
						v.ID, v.Revision, err = row.ID, row.Revision, e
					}
				default:
					if before == nil {
						count, err := sqlc.New(tx).CountResourceDirectories(ctx, v.Course)
						if err != nil {
							return v, err
						}
						if count >= 500 {
							return v, app.Invalid()
						}
					}
					if before != nil && (before.Course != v.Course || v.Parent == id) {
						return v, app.Invalid()
					}
					names, e := json.Marshal(v.Names)
					if e != nil {
						return v, e
					}
					if id == "" {
						row, e := sqlc.New(tx).CreateResourceDirectory(ctx, sqlc.CreateResourceDirectoryParams{
							Sid:       sid,
							Course:    v.Course,
							Parent:    v.Parent,
							Names:     names,
							SortOrder: int64(v.Sort),
							Status:    v.Status,
						})
						v.ID, v.Revision, err = row.ID, row.Revision, e
					} else {
						row, e := sqlc.New(tx).UpdateResourceDirectory(ctx, sqlc.UpdateResourceDirectoryParams{
							Parent:    v.Parent,
							Names:     names,
							SortOrder: int64(v.Sort),
							Status:    v.Status,
							Sid:       sid,
							Course:    v.Course,
							ID:        id,
						})
						v.ID, v.Revision, err = row.ID, row.Revision, e
					}
					if err == nil {
						var invalid bool
						invalid, err = sqlc.New(tx).ResourceDirectoryTooDeep(ctx, v.Course)
						if invalid {
							return v, app.Invalid()
						}
					}
				}
				if err != nil {
					return v, err
				}
				return v, app.InsertAudit(ctx, tx, uid, app.AuditEvent{Action: "resources." + strings.ToLower(name) + "." + action, Scope: sc, Kind: name, Target: v.ID, Before: before, After: v, Reason: b.Reason})
			}))
		}
		app.Register(a, op("POST", path, "createResource"+name), p, func(ctx context.Context, i *TaxWrite) (*out[TaxonomyItem], error) { return save(ctx, i, "", false) })
		app.Register(a, op("PUT", path+"/{id}", "updateResource"+name), p, func(ctx context.Context, i *taxUpdate) (*out[TaxonomyItem], error) {
			return save(ctx, &i.TaxWrite, i.ID, false)
		})
		if table == dirs {
			app.Register(a, op("DELETE", path+"/{id}", "deleteResourceDirectory"), p, func(ctx context.Context, i *taxDelete) (*out[TaxonomyItem], error) {
				v := &TaxWrite{SchoolPath: i.SchoolPath, Key: i.Key}
				v.Body.Revision = i.Body.Expected
				v.Body.Reason = i.Body.Reason
				return save(ctx, v, i.ID, true)
			})
		}
	}
}
