package app

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/danielgtaylor/huma/v2"
)

// Nullable identifiers and numbers have three PATCH states: absent, null, value.
type optionalValue[T any] struct {
	Sent  bool
	Value *T
}

func (v *optionalValue[T]) UnmarshalJSON(data []byte) error {
	v.Sent = true
	return json.Unmarshal(data, &v.Value)
}

func (v optionalValue[T]) Schema(r huma.Registry) *huma.Schema {
	schema := *r.Schema(reflect.TypeFor[T](), true, "")
	schema.Nullable = true
	return &schema
}

func (v optionalValue[T]) set(dest **T) {
	if v.Sent {
		*dest = v.Value
	}
}

type EntryFields struct {
	CampusID     optionalValue[string] `json:"campus_id,omitempty" format:"uuid"`
	DepartmentID optionalValue[string] `json:"department_id,omitempty" format:"uuid"`
	Aliases      []string              `json:"aliases,omitempty" nullable:"false" maxItems:"100"`
}

func (in EntryFields) applyEntry(e *catalog.Entry) {
	in.CampusID.set(&e.CampusID)
	in.DepartmentID.set(&e.DepartmentID)
	if in.Aliases != nil {
		e.Aliases = in.Aliases
	}
}

type CourseFields struct {
	EntryFields
	CategoryID  optionalValue[string]  `json:"category_id,omitempty" format:"uuid"`
	NatureID    optionalValue[string]  `json:"nature_id,omitempty" format:"uuid"`
	CourseCode  *string                `json:"course_code,omitempty" maxLength:"100"`
	EnglishName *string                `json:"english_name,omitempty" maxLength:"300"`
	Credits     optionalValue[float64] `json:"credits,omitempty" minimum:"0" maximum:"100"`
	Hours       optionalValue[float64] `json:"hours,omitempty" minimum:"0" maximum:"1000"`
	Description *string                `json:"description,omitempty" maxLength:"10000"`
	FormerCodes []string               `json:"former_codes,omitempty" nullable:"false" maxItems:"100"`
	FormerNames []string               `json:"former_names,omitempty" nullable:"false" maxItems:"100"`
	TeacherIDs  []string               `json:"teacher_ids,omitempty" nullable:"false" maxItems:"200"`
}

func (in CourseFields) applyCourse(c *catalog.CourseItem) {
	in.applyEntry(&c.Entry)
	in.CategoryID.set(&c.CategoryID)
	in.NatureID.set(&c.NatureID)
	in.Credits.set(&c.Credits)
	in.Hours.set(&c.Hours)
	assign(&c.EnglishName, in.EnglishName)
	assign(&c.CourseCode, in.CourseCode)
	assign(&c.Description, in.Description)
	if in.FormerCodes != nil {
		c.FormerCodes = in.FormerCodes
	}
	if in.FormerNames != nil {
		c.FormerNames = in.FormerNames
	}
	if in.TeacherIDs != nil {
		c.TeacherIDs = in.TeacherIDs
	}
}

type TeacherFields struct {
	EntryFields
	Title       *string `json:"title,omitempty" maxLength:"120"`
	Bio         *string `json:"bio,omitempty" maxLength:"10000"`
	AvatarURL   *string `json:"avatar_url,omitempty" maxLength:"2048" pattern:"^(https?://\\S+)?$"`
	HomepageURL *string `json:"homepage_url,omitempty" maxLength:"2048" pattern:"^(https?://\\S+)?$"`
}

func (in TeacherFields) applyTeacher(t *catalog.Teacher) {
	in.applyEntry(&t.Entry)
	assign(&t.Title, in.Title)
	assign(&t.Bio, in.Bio)
	assign(&t.AvatarURL, in.AvatarURL)
	assign(&t.HomepageURL, in.HomepageURL)
}

type createCourse struct {
	CreateRecord
	CourseFields
}

type patchCourse struct {
	EditRecord
	RevisionInput
	CourseFields
}

type createTeacher struct {
	CreateRecord
	TeacherFields
}

type patchTeacher struct {
	EditRecord
	RevisionInput
	TeacherFields
}

type mergeInput struct {
	SchoolPathInput
	ID   string `path:"id" format:"uuid"`
	Key  string `header:"Idempotency-Key" required:"true"`
	Body struct {
		ReasonInput
		TargetID       string `json:"target_id" format:"uuid"`
		SourceRevision int64  `json:"source_revision" minimum:"1"`
		TargetRevision int64  `json:"target_revision" minimum:"1"`
	}
}

func (in mergeInput) merge() catalog.Merge {
	return catalog.Merge{SourceID: in.ID, TargetID: in.Body.TargetID, SourceRevision: in.Body.SourceRevision, TargetRevision: in.Body.TargetRevision}
}

func (a *routes) entryRoutes() {
	policy := AdminPolicy(catalogManage, ScopeResource)
	const courses = adminSchoolPath + "/courses"
	const teachers = adminSchoolPath + "/teachers"
	Register(a.API, op("POST", courses, "createCourse"), policy, func(ctx context.Context, in *createInput[createCourse]) (*output[catalog.CourseItem], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "course", action: "create", school: in.School, reason: b.Reason, key: in.Key, request: in}
		opt.authorize = func(w *catalog.Writer) error {
			_, err := w.CheckCampus(ctx, b.CampusID.Value)
			return err
		}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (catalog.CourseItem, error) {
			c := catalog.CourseItem{TeacherIDs: []string{}}
			c.Entry = catalog.Entry{Record: b.record(), Aliases: []string{}}
			c.FormerCodes, c.FormerNames = []string{}, []string{}
			b.applyCourse(&c)
			saved, err := tx.SaveCourse(ctx, c)
			if err != nil {
				return saved, err
			}
			tx.target = saved.ID
			tx.campus = tx.CampusSlug(saved.CampusID)
			return saved, nil
		})
	})
	Register(a.API, op("PATCH", courses+"/{id}", "updateCourse"), policy, func(ctx context.Context, in *patchInput[patchCourse]) (*output[catalog.CourseItem], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "course", action: "update", exclusive: b.CampusID.Sent, school: in.School, reason: b.Reason}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (catalog.CourseItem, error) {
			c, err := tx.Course(ctx, in.ID)
			if err != nil {
				return c, err
			}
			if c.Revision != b.Revision {
				return c, Conflict()
			}
			tx.before, tx.target = c, c.ID
			oldCampus := tx.CampusSlug(c.CampusID)
			b.apply(&c.Record)
			b.applyCourse(&c)
			saved, err := tx.SaveCourse(ctx, c)
			if err != nil {
				return saved, err
			}
			tx.campus = tx.CampusSlug(saved.CampusID)
			if tx.campus != oldCampus {
				tx.campus = "*"
				return saved, tx.MoveReviewCampus(ctx, "course", saved.ID, saved.CampusID)
			}
			return saved, nil
		})
	})
	Register(a.API, op("POST", courses+"/{id}/merge", "mergeCourse"), policy, func(ctx context.Context, in *mergeInput) (*output[catalog.CourseItem], error) {
		m := in.merge()
		var pair catalog.Pair[catalog.CourseItem]
		opt := catalogWrite{api: a, kind: "course", action: "merge", school: in.School, reason: in.Body.Reason, key: in.Key, exclusive: true, request: in}
		opt.authorize = func(w *catalog.Writer) error {
			var err error
			pair, err = w.CoursePair(ctx, m)
			return err
		}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (catalog.CourseItem, error) {
			tx.before, tx.target = pair, pair.Source.ID
			after, err := tx.MergeCourses(ctx, m, pair)
			if err != nil {
				return after.Target, err
			}
			tx.after = after
			tx.campus = tx.CampusSlug(pair.Source.CampusID)
			if tx.campus != tx.CampusSlug(pair.Target.CampusID) {
				tx.campus = "*"
			}
			return after.Target, nil
		})
	})
	Register(a.API, op("POST", teachers, "createTeacher"), policy, func(ctx context.Context, in *createInput[createTeacher]) (*output[catalog.Teacher], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "teacher", action: "create", school: in.School, reason: b.Reason, key: in.Key, request: in}
		opt.authorize = func(w *catalog.Writer) error {
			_, err := w.CheckCampus(ctx, b.CampusID.Value)
			return err
		}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (catalog.Teacher, error) {
			t := catalog.Teacher{Entry: catalog.Entry{Record: b.record(), Aliases: []string{}}}
			b.applyTeacher(&t)
			saved, err := tx.SaveTeacher(ctx, t)
			if err != nil {
				return saved, err
			}
			tx.target = saved.ID
			tx.campus = tx.CampusSlug(saved.CampusID)
			return saved, nil
		})
	})
	Register(a.API, op("PATCH", teachers+"/{id}", "updateTeacher"), policy, func(ctx context.Context, in *patchInput[patchTeacher]) (*output[catalog.Teacher], error) {
		b := in.Body
		opt := catalogWrite{api: a, kind: "teacher", action: "update", exclusive: b.CampusID.Sent, school: in.School, reason: b.Reason}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (catalog.Teacher, error) {
			t, err := tx.Teacher(ctx, in.ID)
			if err != nil {
				return t, err
			}
			if t.Revision != b.Revision {
				return t, Conflict()
			}
			tx.before, tx.target = t, t.ID
			oldCampus := tx.CampusSlug(t.CampusID)
			b.apply(&t.Record)
			b.applyTeacher(&t)
			saved, err := tx.SaveTeacher(ctx, t)
			if err != nil {
				return saved, err
			}
			tx.campus = tx.CampusSlug(saved.CampusID)
			if tx.campus != oldCampus {
				tx.campus = "*"
				return saved, tx.MoveReviewCampus(ctx, "teacher", saved.ID, saved.CampusID)
			}
			return saved, nil
		})
	})
	Register(a.API, op("POST", teachers+"/{id}/merge", "mergeTeacher"), policy, func(ctx context.Context, in *mergeInput) (*output[catalog.Teacher], error) {
		m := in.merge()
		var pair catalog.Pair[catalog.Teacher]
		opt := catalogWrite{api: a, kind: "teacher", action: "merge", school: in.School, reason: in.Body.Reason, key: in.Key, exclusive: true, request: in}
		opt.authorize = func(w *catalog.Writer) error {
			var err error
			pair, err = w.TeacherPair(ctx, m)
			return err
		}
		return writeCatalog(ctx, opt, func(tx *catalogTx) (catalog.Teacher, error) {
			tx.before, tx.target = pair, pair.Source.ID
			after, err := tx.MergeTeachers(ctx, m, pair)
			if err != nil {
				return after.Target, err
			}
			tx.after = after
			tx.campus = tx.CampusSlug(pair.Source.CampusID)
			if tx.campus != tx.CampusSlug(pair.Target.CampusID) {
				tx.campus = "*"
			}
			return after.Target, nil
		})
	})
}
