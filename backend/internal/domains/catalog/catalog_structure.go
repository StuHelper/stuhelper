package catalog

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
)

type createSchoolInput struct {
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body struct {
		CreateRecord
		Slug        string `json:"slug" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		Code        string `json:"code,omitempty" maxLength:"64"`
		ShortName   string `json:"short_name,omitempty" maxLength:"100"`
		EnglishName string `json:"english_name,omitempty" maxLength:"300"`
		Description string `json:"description,omitempty" maxLength:"10000"`
	}
}

type patchSchoolInput struct {
	SchoolPathInput
	Body struct {
		EditRecord
		RevisionInput
		Code        *string `json:"code,omitempty" maxLength:"64"`
		ShortName   *string `json:"short_name,omitempty" maxLength:"100"`
		EnglishName *string `json:"english_name,omitempty" maxLength:"300"`
		Description *string `json:"description,omitempty" maxLength:"10000"`
	}
}

type createCampusInput struct {
	SchoolPathInput
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body struct {
		CreateRecord
		Slug      string `json:"slug" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
		ShortName string `json:"short_name,omitempty" maxLength:"100"`
	}
}

type patchCampusInput struct {
	SchoolPathInput
	Campus string `path:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
	Body   struct {
		EditRecord
		RevisionInput
		ShortName *string `json:"short_name,omitempty" maxLength:"100"`
	}
}

type createDepartment struct {
	CreateRecord
	Code string `json:"code,omitempty" maxLength:"64"`
}

type patchDepartment struct {
	EditRecord
	RevisionInput
	Code *string `json:"code,omitempty" maxLength:"64"`
}

type createTaxonomy struct {
	CreateRecord
	Kind      string `json:"kind" enum:"category,nature"`
	SortOrder int32  `json:"sort_order,omitempty"`
}

type patchTaxonomyInput struct {
	SchoolPathInput
	Kind string `path:"kind" enum:"category,nature"`
	ID   string `path:"id" format:"uuid"`
	Body struct {
		EditRecord
		RevisionInput
		SortOrder *int32 `json:"sort_order,omitempty"`
	}
}

func (a *routes) structureRoutes() {
	global := appcore.AdminPolicy("catalog.schools.manage", appcore.ScopeGlobal)
	scoped := appcore.AdminPolicy(catalogManage, appcore.ScopeScoped)
	appcore.Register(a.API, op("POST", adminSchoolsPath, "createSchool"), global, func(ctx context.Context, in *createSchoolInput) (*output[School], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "school", action: "create", reason: b.Reason, key: in.Key, request: in}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (School, error) {
			tx.target = b.Slug
			return tx.SaveSchool(ctx, School{Record: b.record(), Slug: b.Slug, Code: b.Code, ShortName: b.ShortName, EnglishName: b.EnglishName, Description: b.Description})
		})
	})
	appcore.Register(a.API, op("PATCH", adminSchoolPath, "updateSchool"), global, func(ctx context.Context, in *patchSchoolInput) (*output[School], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "school", action: "update", school: in.School, reason: b.Reason, exclusive: true}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (School, error) {
			s := tx.School()
			if s.Revision != b.Revision {
				return s, appcore.Conflict()
			}
			tx.before, tx.target = s, s.Slug
			b.apply(&s.Record)
			assign(&s.Code, b.Code)
			assign(&s.ShortName, b.ShortName)
			assign(&s.EnglishName, b.EnglishName)
			assign(&s.Description, b.Description)
			return tx.SaveSchool(ctx, s)
		})
	})
	appcore.Register(a.API, op("POST", adminSchoolPath+"/campuses", "createCampus"), scoped, func(ctx context.Context, in *createCampusInput) (*output[Campus], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "campus", action: "create", school: in.School, campus: b.Slug, reason: b.Reason, key: in.Key, request: in}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (Campus, error) {
			tx.target = b.Slug
			return tx.SaveCampus(ctx, Campus{Record: b.record(), Slug: b.Slug, ShortName: b.ShortName})
		})
	})
	appcore.Register(a.API, op("PATCH", adminSchoolPath+"/campuses/{campus}", "updateCampus"), scoped, func(ctx context.Context, in *patchCampusInput) (*output[Campus], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "campus", action: "update", school: in.School, campus: in.Campus, reason: b.Reason}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (Campus, error) {
			c, err := tx.Campus(ctx, in.Campus)
			if err != nil {
				return c, err
			}
			if err = tx.recheck(); err != nil {
				return c, err
			}
			if c.Revision != b.Revision {
				return c, appcore.Conflict()
			}
			tx.before, tx.target = c, c.Slug
			b.apply(&c.Record)
			assign(&c.ShortName, b.ShortName)
			return tx.SaveCampus(ctx, c)
		})
	})
	appcore.Register(a.API, op("POST", adminSchoolPath+"/departments", "createDepartment"), scoped, func(ctx context.Context, in *createInput[createDepartment]) (*output[Department], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "department", action: "create", school: in.School, reason: b.Reason, key: in.Key, request: in}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (Department, error) {
			d, err := tx.SaveDepartment(ctx, Department{Record: b.record(), Code: b.Code})
			tx.target = d.ID
			return d, err
		})
	})
	appcore.Register(a.API, op("PATCH", adminSchoolPath+"/departments/{id}", "updateDepartment"), scoped, func(ctx context.Context, in *patchInput[patchDepartment]) (*output[Department], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "department", action: "update", school: in.School, reason: b.Reason}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (Department, error) {
			d, err := tx.Department(ctx, in.ID)
			if err != nil {
				return d, err
			}
			if err = tx.recheck(); err != nil {
				return d, err
			}
			if d.Revision != b.Revision {
				return d, appcore.Conflict()
			}
			tx.before, tx.target = d, d.ID
			b.apply(&d.Record)
			assign(&d.Code, b.Code)
			return tx.SaveDepartment(ctx, d)
		})
	})
	appcore.Register(a.API, op("POST", adminSchoolPath+"/taxonomies", "createTaxonomy"), scoped, func(ctx context.Context, in *createInput[createTaxonomy]) (*output[Taxonomy], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: b.Kind, action: "create", school: in.School, reason: b.Reason, key: in.Key, request: in}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (Taxonomy, error) {
			t, err := tx.SaveTaxonomy(ctx, b.Kind, Taxonomy{Record: b.record(), SortOrder: b.SortOrder})
			tx.target = t.ID
			return t, err
		})
	})
	appcore.Register(a.API, op("PATCH", adminSchoolPath+"/taxonomies/{kind}/{id}", "updateTaxonomy"), scoped, func(ctx context.Context, in *patchTaxonomyInput) (*output[Taxonomy], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: in.Kind, action: "update", school: in.School, reason: b.Reason}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (Taxonomy, error) {
			t, err := tx.Taxonomy(ctx, in.Kind, in.ID)
			if err != nil {
				return t, err
			}
			if err = tx.recheck(); err != nil {
				return t, err
			}
			if t.Revision != in.Body.Revision {
				return t, appcore.Conflict()
			}
			tx.before, tx.target = t, t.ID
			b.apply(&t.Record)
			assign(&t.SortOrder, b.SortOrder)
			return tx.SaveTaxonomy(ctx, in.Kind, t)
		})
	})
}
