package catalog

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
)

func (w *Writer) School() School { return w.school }

func (w *Writer) SaveSchool(ctx context.Context, s School) (School, error) {
	if !validRecord(s.Record) {
		return School{}, ErrInvalid
	}
	if s.ID == "" {
		return decode[School](w.q.CreateSchool(ctx, sqlc.CreateSchoolParams{Slug: s.Slug, Name: s.Name, Code: s.Code, ShortName: s.ShortName, EnglishName: s.EnglishName, Description: s.Description, Status: s.Status}))
	}
	return decode[School](w.q.UpdateSchool(ctx, sqlc.UpdateSchoolParams{Slug: s.Slug, Name: s.Name, Code: s.Code, ShortName: s.ShortName, EnglishName: s.EnglishName, Description: s.Description, Status: s.Status}))
}

func (w *Writer) Campus(ctx context.Context, slug string) (Campus, error) {
	return decode[Campus](w.q.LockCampus(ctx, sqlc.LockCampusParams{SchoolID: w.school.ID, Slug: slug}))
}

func (w *Writer) SaveCampus(ctx context.Context, c Campus) (Campus, error) {
	if !validRecord(c.Record) {
		return Campus{}, ErrInvalid
	}
	if c.ID == "" {
		return decode[Campus](w.q.CreateCampus(ctx, sqlc.CreateCampusParams{SchoolID: w.school.ID, Slug: c.Slug, Name: c.Name, ShortName: c.ShortName, Status: c.Status}))
	}
	return decode[Campus](w.q.UpdateCampus(ctx, sqlc.UpdateCampusParams{SchoolID: w.school.ID, Slug: c.Slug, Name: c.Name, ShortName: c.ShortName, Status: c.Status}))
}

func (w *Writer) Department(ctx context.Context, id string) (Department, error) {
	return decode[Department](w.q.LockDepartment(ctx, sqlc.LockDepartmentParams{SchoolID: w.school.ID, ID: id}))
}

func (w *Writer) SaveDepartment(ctx context.Context, d Department) (Department, error) {
	if !validRecord(d.Record) {
		return Department{}, ErrInvalid
	}
	if d.ID == "" {
		return decode[Department](w.q.CreateDepartment(ctx, sqlc.CreateDepartmentParams{SchoolID: w.school.ID, Code: d.Code, Name: d.Name, Status: d.Status}))
	}
	return decode[Department](w.q.UpdateDepartment(ctx, sqlc.UpdateDepartmentParams{SchoolID: w.school.ID, ID: d.ID, Code: d.Code, Name: d.Name, Status: d.Status}))
}

func (w *Writer) Taxonomy(ctx context.Context, kind, id string) (Taxonomy, error) {
	switch kind {
	case "category":
		return decode[Taxonomy](w.q.LockCategory(ctx, sqlc.LockCategoryParams{SchoolID: w.school.ID, ID: id}))
	case "nature":
		return decode[Taxonomy](w.q.LockNature(ctx, sqlc.LockNatureParams{SchoolID: w.school.ID, ID: id}))
	}
	return Taxonomy{}, ErrInvalid
}

func (w *Writer) SaveTaxonomy(ctx context.Context, kind string, t Taxonomy) (Taxonomy, error) {
	if !validRecord(t.Record) {
		return Taxonomy{}, ErrInvalid
	}
	switch kind {
	case "category":
		if t.ID == "" {
			return decode[Taxonomy](w.q.CreateCategory(ctx, sqlc.CreateCategoryParams{SchoolID: w.school.ID, Name: t.Name, SortOrder: t.SortOrder, Status: t.Status}))
		}
		return decode[Taxonomy](w.q.UpdateCategory(ctx, sqlc.UpdateCategoryParams{SchoolID: w.school.ID, ID: t.ID, Name: t.Name, SortOrder: t.SortOrder, Status: t.Status}))
	case "nature":
		if t.ID == "" {
			return decode[Taxonomy](w.q.CreateNature(ctx, sqlc.CreateNatureParams{SchoolID: w.school.ID, Name: t.Name, SortOrder: t.SortOrder, Status: t.Status}))
		}
		return decode[Taxonomy](w.q.UpdateNature(ctx, sqlc.UpdateNatureParams{SchoolID: w.school.ID, ID: t.ID, Name: t.Name, SortOrder: t.SortOrder, Status: t.Status}))
	}
	return Taxonomy{}, ErrInvalid
}
