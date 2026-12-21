package resources

import (
	"context"
	"math"
	"regexp"
	"slices"
	"strings"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/jackc/pgx/v5"
)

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
	Sort     int               `json:"sort_order,omitempty"`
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
type meta struct {
	Categories []TaxonomyItem `json:"categories" nullable:"false"`
	MaxFiles   int            `json:"max_files"`
	MaxBytes   int64          `json:"max_bytes"`
	Enabled    bool           `json:"upload_enabled"`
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

const cats = "core.resource_categories"
const dirs = "core.resource_directories"

func taxonomyList(ctx context.Context, q queryer, table, school, course string, all bool) ([]TaxonomyItem, error) {
	query := "SELECT to_jsonb(t) FROM " + table + " t JOIN core.schools s ON s.id=t.school_id WHERE s.slug=$1 AND ($2 OR (s.status='active' AND t.status='active'))"
	args := []any{school, all}
	if table == dirs {
		query += " AND t.course_id=$3 AND ($2 OR EXISTS (SELECT FROM core.courses c WHERE c.id=t.course_id AND c.status='active')) ORDER BY t.sort_order,t.id LIMIT 500"
		args = append(args, course)
	} else {
		query += " ORDER BY t.sort_order,t.id"
	}
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[TaxonomyItem])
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

func (*Extension) taxonomy(a *app.API) {
	app.Register(a, op("GET", schoolPath+"/meta", "resourceMeta"), read, func(ctx context.Context, i *SchoolPath) (*out[meta], error) {
		var m meta
		var err error
		if m.Categories, err = taxonomyList(ctx, a.Pool(), cats, i.School, "", false); err != nil {
			return nil, err
		}
		limits, err := attachment.Policy(ctx, a, i.School, "resource_file")
		if err != nil {
			return nil, err
		}
		m.MaxBytes = limits.Max
		m.Enabled = limits.Enabled
		snapshot, err := a.Store().Snapshot(ctx, i.School, files)
		m.MaxFiles, _ = app.PolicyValue(snapshot, files)
		return reply(m, err)
	})
	app.Register(a, op("GET", schoolPath+"/directories", "listPublicResourceDirectories"), read, func(ctx context.Context, i *directoryOptions) (*out[[]TaxonomyItem], error) {
		return reply(taxonomyList(ctx, a.Pool(), dirs, i.School, i.Course, false))
	})
	const adminTaxonomy = "/api/v1/admin/schools/{school}/resource-"
	options := app.AdminPolicy(manage, app.ScopeScoped)
	options.Cache = app.CachePrivateETag
	app.Register(a, op("GET", adminTaxonomy+"directories", "listResourceDirectories"), options, func(ctx context.Context, i *directoryOptions) (*out[[]TaxonomyItem], error) {
		return reply(taxonomyList(ctx, a.Pool(), dirs, i.School, i.Course, true))
	})
	app.Register(a, op("GET", adminTaxonomy+"categories", "listResourceCategories"), options, func(ctx context.Context, i *SchoolPath) (*out[[]TaxonomyItem], error) {
		return reply(taxonomyList(ctx, a.Pool(), cats, i.School, "", true))
	})
	app.Register(a, op("GET", adminTaxonomy+"courses", "listResourceCourses"), options, func(ctx context.Context, i *courseOptions) (*out[[]resourceCourse], error) {
		words := strings.Fields(i.Q)
		rows, err := a.Pool().Query(ctx, `SELECT c.id::text,c.short_code,c.course_code,c.name FROM core.courses c
 JOIN core.schools s ON s.id=c.school_id
 CROSS JOIN LATERAL (SELECT ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names AS terms) search
 WHERE s.slug=$1 AND c.status='active' AND ($2='' OR c.id=nullif($2,'')::uuid)
 AND (cardinality($3::text[])=0 OR (core.search_tokens(terms) @> core.search_query_tokens($3)
 AND NOT EXISTS(SELECT FROM unnest($3) term WHERE strpos(lower(core.join_text(terms)),lower(term))=0))
 OR (length($4::text)>=3 AND $4 OPERATOR(extensions.<%) core.join_text(terms) AND extensions.word_similarity($4,core.join_text(terms))>0.8))
 ORDER BY c.name,c.course_code,c.id LIMIT $5`, i.School, i.ID, words, strings.Join(words, " "), i.Limit)
		if err != nil {
			return nil, err
		}
		return reply(pgx.CollectRows(rows, pgx.RowToStructByPos[resourceCourse]))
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
				if err := tx.QueryRow(ctx, "SELECT id::text FROM core.schools WHERE slug=$1 FOR NO KEY UPDATE", i.School).Scan(&sid); err != nil {
					return err
				}
				_, err := app.AuthorizeInTx(ctx, tx, manage, sc, b.Reason)
				return err
			}}, func(tx pgx.Tx) (TaxonomyItem, error) {
				action := "create"
				var before *TaxonomyItem
				var err error
				if id != "" {
					action = "update"
					before = &TaxonomyItem{}
					if err = tx.QueryRow(ctx, "SELECT to_jsonb(t) FROM "+table+" t WHERE school_id=$1 AND id=$2 FOR UPDATE", sid, id).Scan(before); err != nil {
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
					var used bool
					err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM core.resources WHERE directory_id=$1 UNION ALL SELECT FROM core.resource_directories WHERE parent_id=$1)", id).Scan(&used)
					if err != nil {
						return v, err
					}
					if used {
						return v, app.Conflict()
					}
					_, err = tx.Exec(ctx, "DELETE FROM core.resource_directories WHERE id=$1", id)
				case table == cats:
					if v.Fields == nil {
						v.Fields = []attributeField{}
					}
					args := []any{sid, v.Slug, v.Names, v.Fields, v.Group, v.Sort, v.Status}
					sql := "INSERT INTO core.resource_categories(school_id,slug,names,fields_schema,group_by_field,sort_order,status) VALUES($1,$2,$3,$4,$5,$6,$7)"
					if id != "" {
						sql = "UPDATE core.resource_categories SET slug=$2,names=$3,fields_schema=$4,group_by_field=$5,sort_order=$6,status=$7,revision=revision+1,updated_at=now() WHERE school_id=$1 AND id=$8"
						args = append(args, id)
					}
					err = tx.QueryRow(ctx, sql+" RETURNING id::text,revision", args...).Scan(&v.ID, &v.Revision)
				default:
					if before == nil {
						var count int
						if err = tx.QueryRow(ctx, "SELECT count(*) FROM core.resource_directories WHERE course_id=$1", v.Course).Scan(&count); err != nil {
							return v, err
						}
						if count >= 500 {
							return v, app.Invalid()
						}
					}
					if before != nil && (before.Course != v.Course || v.Parent == id) {
						return v, app.Invalid()
					}
					args := []any{sid, v.Course, v.Parent, v.Names, v.Sort, v.Status}
					sql := "INSERT INTO core.resource_directories(school_id,course_id,parent_id,names,sort_order,status) VALUES($1,$2,nullif($3,'')::uuid,$4,$5,$6)"
					if id != "" {
						sql = "UPDATE core.resource_directories SET parent_id=nullif($3,'')::uuid,names=$4,sort_order=$5,status=$6,revision=revision+1,updated_at=now() WHERE school_id=$1 AND course_id=$2 AND id=$7"
						args = append(args, id)
					}
					err = tx.QueryRow(ctx, sql+" RETURNING id::text,revision", args...).Scan(&v.ID, &v.Revision)
					if err == nil {
						var invalid bool
						err = tx.QueryRow(ctx, `WITH RECURSIVE depth(id,parent_id,n) AS (
 SELECT id,parent_id,1 FROM core.resource_directories WHERE course_id=$1 UNION ALL
 SELECT d.id,d.parent_id,x.n+1 FROM depth x JOIN core.resource_directories d ON d.id=x.parent_id WHERE x.n<=16)
 SELECT EXISTS(SELECT FROM depth WHERE n>16)`, v.Course).Scan(&invalid)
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
