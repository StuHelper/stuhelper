package catalog

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type demoCourse struct {
	code, name, english, alias, description string
	credits, hours                          float64
}

type demoCampus struct {
	slug, department, teacher, bio string
	category, nature               string
	courses                        []demoCourse
}

type demoSchool struct {
	slug, code, name string
	campuses         []demoCampus
}

// Seed only populates new synthetic schools, preserving any subsequent edits.
func Seed(ctx context.Context, p *pgxpool.Pool) error {
	schools := []demoSchool{
		{slug: "east", code: "90001", name: "东部示例学校", campuses: []demoCampus{
			{slug: "main", department: "数学系", teacher: "张示例", bio: "从事基础数学课程教学与教研工作。", category: "基础课", nature: "必修", courses: []demoCourse{
				{code: "MATH101", name: "高等数学", english: "Advanced Mathematics", alias: "高数", credits: 5, hours: 80, description: "讲授一元与多元微积分、级数及常微分方程等基础内容。"},
				{code: "MATH102", name: "线性代数", english: "Linear Algebra", alias: "线代", credits: 3, hours: 48, description: "讲授矩阵运算、线性方程组、特征值与二次型。"},
			}},
			{slug: "south", department: "计算机系", teacher: "李示例", bio: "从事计算机基础课程教学与实验指导。", category: "专业课", nature: "选修", courses: []demoCourse{
				{code: "CS101", name: "程序设计", english: "Programming", alias: "编程", credits: 3.5, hours: 64, description: "讲授结构化程序设计、基础数据结构与算法实践。"},
			}},
		}},
		{slug: "west", code: "90002", name: "西部示例学校", campuses: []demoCampus{
			{slug: "north", department: "科学系", teacher: "王示例", bio: "从事大学物理公共课程教学与实验建设。", courses: []demoCourse{
				{code: "SCI101", name: "基础物理", english: "Basic Physics", alias: "物理", credits: 4, hours: 64, description: "讲授力学、电磁学与光学基础理论。"},
			}},
		}},
	}
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		for _, s := range schools {
			if err := s.seed(ctx, tx); err != nil {
				return err
			}
		}
		return nil
	})
}

func demoRecord(name string) Record { return Record{Name: name, Status: "active"} }

func (s demoSchool) seed(ctx context.Context, tx pgx.Tx) error {
	w, err := NewWriter(ctx, tx, Options{Allows: func(string) bool { return true }})
	if err != nil {
		return err
	}
	if _, err = w.q.LockSchool(ctx, s.slug); err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	w.school, err = w.SaveSchool(ctx, School{
		Record: demoRecord(s.name), Slug: s.slug, Code: s.code, EnglishName: s.slug + " demo school",
	})
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO core.terms(school_id,code,name,starts_on,ends_on)
 VALUES ($1,'2025-fall','Fall 2025','2025-09-01','2026-01-31'),
        ($1,'2026-spring','Spring 2026','2026-02-01','2026-07-31')`, w.school.ID); err != nil {
		return err
	}
	for i, site := range s.campuses {
		if err = site.seed(ctx, w, int32(i)); err != nil {
			return err
		}
	}
	return nil
}

func (site demoCampus) seed(ctx context.Context, w *Writer, order int32) error {
	campus, err := w.SaveCampus(ctx, Campus{Record: demoRecord(site.slug + " campus"), Slug: site.slug})
	if err != nil {
		return err
	}
	dept, err := w.SaveDepartment(ctx, Department{Record: demoRecord(site.department)})
	if err != nil {
		return err
	}
	entry := Entry{CampusID: &campus.ID, DepartmentID: &dept.ID, Record: demoRecord(site.teacher), Aliases: []string{w.school.Slug + " tutor"}}
	teacher, err := w.SaveTeacher(ctx, Teacher{Entry: entry, Title: "讲师", Bio: site.bio})
	if err != nil {
		return err
	}
	taxonomy := func(kind, name string) (*string, error) {
		if name == "" {
			return nil, nil
		}
		t, err := w.SaveTaxonomy(ctx, kind, Taxonomy{Record: demoRecord(name), SortOrder: order})
		return &t.ID, err
	}
	category, err := taxonomy("category", site.category)
	if err != nil {
		return err
	}
	nature, err := taxonomy("nature", site.nature)
	if err != nil {
		return err
	}
	for _, demo := range site.courses {
		credits, hours := demo.credits, demo.hours
		c := CourseItem{TeacherIDs: []string{teacher.ID}}
		c.Entry = Entry{Record: demoRecord(demo.name), CampusID: &campus.ID, DepartmentID: &dept.ID, Aliases: []string{demo.alias}}
		c.CourseCode, c.EnglishName, c.Description = demo.code, demo.english, demo.description
		c.Credits, c.Hours = &credits, &hours
		c.FormerCodes, c.FormerNames = []string{}, []string{}
		c.CategoryID, c.NatureID = category, nature
		if _, err = w.SaveCourse(ctx, c); err != nil {
			return err
		}
	}
	return nil
}
