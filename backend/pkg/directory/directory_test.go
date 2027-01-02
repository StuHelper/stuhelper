package directory_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/directory"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5"
)

func TestDirectoryPublication(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	b := app.New()
	config := app.Config{DatabaseURL: d.Owner, RuntimeRole: d.Role, StorageRoot: t.TempDir()}
	if err := b.Migrate(ctx, config); err != nil {
		t.Fatal(err)
	}
	owner, err := app.Open(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if _, err = owner.Exec(ctx, b.PrintGrants(config)); err != nil {
		t.Fatal(err)
	}
	pool, err := app.Open(ctx, d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = b.VerifyCatalogGrants(ctx, pool, d.Role); err != nil {
		t.Fatal(err)
	}
	var sid string
	if err = pool.QueryRow(ctx, "INSERT INTO core.schools(slug,name) VALUES ('demo','Demo') RETURNING id::text").Scan(&sid); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
 INSERT INTO core.course_categories(school_id,name) SELECT id,unnest(ARRAY['PE','A','B','Hidden']) FROM core.schools;
 INSERT INTO core.departments(school_id,name) SELECT id,unnest(ARRAY['X','Y']) FROM core.schools;
 INSERT INTO core.terms(school_id,code,name,starts_on,ends_on,order_key)
 SELECT id,k,k,'2025-06-30','2025-07-31',core.term_order(k) FROM core.schools CROSS JOIN unnest(ARRAY['2024-2025-3','2020-2021-1']) k;
 INSERT INTO core.teachers(school_id,name,short_code,official_matched,official_matched_name)
 SELECT id,'T'||g,(1000000000+g)::text,g=3,'T'||g FROM core.schools,generate_series(1,4) g;
 INSERT INTO core.courses(school_id,name,short_code,category_id)
 SELECT school_id,name,(1000000000+row_number() over(order by name))::text,id FROM core.course_categories;
 INSERT INTO core.term_courses(school_id,course_id,term_id)
 SELECT c.school_id,c.id,t.id FROM core.courses c JOIN core.terms t ON (c.name='B')=(t.order_key<20233);
 INSERT INTO core.course_classes(school_id,term_course_id,name,department_id,category_id,sports_project_code)
 SELECT tc.school_id,tc.id,c.name||d.name,d.id,k.id,CASE WHEN c.name='PE' THEN '01' ELSE '' END
 FROM core.term_courses tc JOIN core.courses c ON c.id=tc.course_id JOIN core.departments d ON true
 JOIN core.course_categories k ON k.name=CASE WHEN c.name='A' AND d.name='Y' THEN 'B' ELSE c.name END;
 INSERT INTO core.class_assignments(school_id,class_id,teacher_id)
 SELECT cl.school_id,cl.id,t.id FROM core.course_classes cl JOIN core.teachers t ON t.name=CASE WHEN cl.name LIKE '%X' THEN 'T1' ELSE 'T2' END
 WHERE cl.name NOT LIKE 'Hidden%';
 INSERT INTO core.course_teachers(course_id,teacher_id) SELECT c.id,t.id FROM core.courses c,core.teachers t WHERE c.name='A' AND t.name='T4';`)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	var result directory.State
	names := map[string]string{
		"zh-CN": "乒乓球", "en-US": "Table Tennis", "fr-FR": "Tennis de table", "ru-RU": "Настольный теннис",
		"ja-JP": "卓球", "ko-KR": "탁구", "es-ES": "Tenis de mesa", "ar-EG": "تنس الطاولة",
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		p := directory.Policy{Mode: "governed", Year: 2023, Season: "autumn", SportsCategory: "PE", HiddenCategories: []string{"Hidden"}, Aliases: []directory.Alias{{From: "A", To: "Group", RetireSource: true}}}
		ids, e := directory.Provision(ctx, tx, sid, p, []directory.Project{{Key: "ball", Name: "Ball", Codes: []string{"01"}, Labels: names}})
		if e != nil {
			return e
		}
		id = ids["ball"]
		result, e = directory.Publish(ctx, tx, sid, -1, nil, false)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Current.Courses != 3 || result.Current.Teachers != 3 || result.Current.Sports != 1 {
		t.Fatalf("summary %+v", result)
	}
	q := sqlc.New(pool)
	for locale, label := range names {
		hits, e := q.SearchCatalog(ctx, sqlc.SearchCatalogParams{School: "demo", Kind: "course", Query: label, Words: strings.Fields(label), AllowedScopes: []string{"demo:course"}, PageSize: 10})
		if e != nil || len(hits) != 1 || hits[0].ID != id {
			t.Fatalf("search %s: %+v %v", locale, hits, e)
		}
		data, e := q.BrowseCourses(ctx, sqlc.BrowseCoursesParams{School: "demo", Words: strings.Fields(label), PageSize: 10, Ordering: "name"})
		var found struct{ Items []struct{ ID string } }
		if e != nil || json.Unmarshal(data, &found) != nil || len(found.Items) != 1 || found.Items[0].ID != id {
			t.Fatalf("browse %s: %s %v", locale, data, e)
		}
	}
	opts, err := q.CourseReviewOptions(ctx, sqlc.CourseReviewOptionsParams{Sid: sid, Course: id})
	if err != nil || len(opts) != 1 || len(opts[0].Teachers) != 2 {
		t.Fatalf("sports teachers %v %v", opts, err)
	}
	var category, dept string
	if err = pool.QueryRow(ctx, "SELECT k.id::text,d.id::text FROM core.course_categories k,core.departments d WHERE k.name='Group' AND d.name='Y'").Scan(&category, &dept); err != nil {
		t.Fatal(err)
	}
	data, err := q.BrowseCourses(ctx, sqlc.BrowseCoursesParams{School: "demo", Category: category, Department: dept, PageSize: 10, Words: []string{}})
	var page struct{ Total int }
	if err != nil || json.Unmarshal(data, &page) != nil || page.Total != 0 {
		t.Fatalf("cross-class match %s %v", data, err)
	}
	first := result.Active
	for _, rollback := range []bool{false, true, false} {
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			var e error
			result, e = directory.Publish(ctx, tx, sid, -1, nil, rollback)
			return e
		})
		if err != nil || rollback && result.Active != first {
			t.Fatalf("flip %+v %v", result, err)
		}
	}
	var ok bool
	err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM core.directory_editions)=2 AND EXISTS(SELECT FROM core.course_teachers WHERE manual)
 AND NOT EXISTS(SELECT FROM core.visible_courses WHERE name IN ('PE','B')) AND NOT EXISTS(SELECT FROM core.visible_teachers WHERE name='T4')
 AND EXISTS(SELECT FROM core.teaching_history h WHERE h.edition_id=$1 AND h.course_id=$2)
 AND NOT EXISTS(SELECT FROM core.teaching_history h JOIN core.courses c ON c.id=h.course_id WHERE h.edition_id=$1 AND c.name IN ('PE','B'))`, result.Active, id).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("state %v %v", ok, err)
	}
	// Switching to unrestricted skips projection work and preserves rollback to governed.
	unrestricted := directory.Policy{Mode: "unrestricted"}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var e error
		result, e = directory.Publish(ctx, tx, sid, -1, &unrestricted, false)
		return e
	})
	if err != nil || result.Policy.Mode != "unrestricted" || result.Current.Courses != 0 || result.Previous == 0 {
		t.Fatalf("unrestricted publish %+v %v", result, err)
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var e error
		result, e = directory.Publish(ctx, tx, sid, -1, nil, true)
		return e
	})
	if err != nil || result.Policy.Mode != "governed" || result.Current.Courses != 3 {
		t.Fatalf("rollback from unrestricted %+v %v", result, err)
	}
}
