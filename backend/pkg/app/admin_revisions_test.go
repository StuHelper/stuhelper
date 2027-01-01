package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/jackc/pgx/v5"
)

// Hold the target row until both admins have started their requests. The first
// update commits before the second request can compare the locked revision.
func (f reviewFixture) raceAdminWrites(lock, id, path, firstBody, method, staleBody string) {
	t := f.root.t
	t.Helper()
	var first, stale <-chan int
	err := pgx.BeginFunc(t.Context(), f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), lock, id); err != nil {
			return err
		}
		first = requestStatus(f.root, "PUT", path, firstBody)
		f.waitBlocked(tx, 1)
		stale = requestStatus(f.member, method, path, staleBody)
		f.waitBlocked(tx, 2)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := <-first, <-stale; a != 200 || b != 409 {
		t.Fatalf("%s: first PUT %d, stale %s %d", path, a, method, b)
	}
}

func TestRoleRevisionConcurrentUpdateAndDelete(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root := f.root
	root.grant("member", root.createRole("role_manager", "platform.roles.manage", "platform.roles.read", "catalog.read", "catalog.manage"), "")
	role := decode[sqlc.RolesRow](t, root.do("POST", "admin/roles", `{"code":"course_team","permissions":["catalog.read"]}`, 200))
	if role.Revision != 1 {
		t.Fatal(role)
	}
	read := func(c client) sqlc.RolesRow {
		t.Helper()
		for _, row := range decode[[]sqlc.RolesRow](t, c.do("GET", "admin/roles", "", 200)) {
			if row.ID == role.ID {
				return row
			}
		}
		t.Fatal("role missing")
		return sqlc.RolesRow{}
	}
	path := "admin/roles/" + role.ID
	root.do("PUT", path, `{"code":"stale","permissions":["catalog.read"]}`, 422)
	root.do("DELETE", path, `{"expected_revision":0}`, 422)
	const lock = "SELECT id FROM platform.roles WHERE id=$1 FOR UPDATE"
	if read(f.member).Revision != 1 {
		t.Fatal("missing initial revision")
	}
	f.raceAdminWrites(lock, role.ID, path,
		`{"expected_revision":1,"code":"course_team","permissions":["catalog.manage"]}`,
		"PUT", `{"expected_revision":1,"code":"lost","permissions":["catalog.read"],"reason":"concurrent update"}`)
	if got := read(f.member); got.Revision != 2 || got.Code != role.Code || !slices.Equal(got.Permissions, []string{"catalog.manage"}) {
		t.Fatal(got)
	}
	f.raceAdminWrites(lock, role.ID, path,
		`{"expected_revision":2,"code":"renamed_team","permissions":["catalog.manage"]}`,
		"DELETE", `{"expected_revision":2,"reason":"concurrent delete"}`)
	current := read(root)
	if current.Revision != 3 || current.Code != "renamed_team" {
		t.Fatal(current)
	}
	for _, permission := range []string{"catalog.read", "catalog.manage"} {
		body := fmt.Sprintf(`{"expected_revision":%d,"code":%q,"permissions":[%q]}`, current.Revision, current.Code, permission)
		next := decode[sqlc.RolesRow](t, root.do("PUT", path, body, 200))
		if next.Revision != current.Revision+1 || !slices.Equal(next.Permissions, []string{permission}) {
			t.Fatal(next)
		}
		current = next
	}
	root.do("DELETE", path, fmt.Sprintf(`{"expected_revision":%d}`, current.Revision), 204)
}

func TestClassRevisionConcurrentReplacements(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.root.grant("member", f.root.createRole("class_manager", "catalog.manage", "catalog.read"), "")
	read := func(c client) catalog.CourseClass {
		t.Helper()
		path := "admin/schools/east/terms/" + f.terms[0].ID + "/offerings?course_id=" + f.course.ID
		return decode[catalog.AdminOfferingsPage](t, c.do("GET", path, "", 200)).Items[0].Classes[0]
	}
	class := read(f.root)
	if class.Revision < 1 || read(f.member).Revision != class.Revision {
		t.Fatal(class)
	}
	const lock = "SELECT id FROM core.course_classes WHERE id=$1 FOR UPDATE"
	base := "admin/schools/east/classes/" + class.ID
	teachers, schedules := base+"/assignments", base+"/schedules"
	f.root.do("PUT", teachers, `{"assignments":[]}`, 422)
	f.root.do("PUT", schedules, `{"schedules":[]}`, 422)
	stale := fmt.Sprintf(`{"expected_revision":%d,"assignments":[],"reason":"clear"}`, class.Revision)
	f.raceAdminWrites(lock, class.ID, teachers,
		fmt.Sprintf(`{"expected_revision":%d,"assignments":[{"teacher_id":%q,"role":"assistant"}]}`, class.Revision, f.course.TeacherIDs[0]),
		"PUT", stale)
	assigned := read(f.member)
	if assigned.Revision != class.Revision+1 || len(assigned.Teachers) != 1 || assigned.Teachers[0].Role != "assistant" {
		t.Fatal(assigned)
	}
	f.root.do("PUT", schedules, fmt.Sprintf(`{"expected_revision":%d,"schedules":[]}`, class.Revision), 409)
	f.raceAdminWrites(lock, class.ID, schedules,
		fmt.Sprintf(`{"expected_revision":%d,"schedules":[{"weekday":2,"weeks":[1,3],"start_period":2,"end_period":3,"location":"Lab"}]}`, assigned.Revision),
		"PUT", fmt.Sprintf(`{"expected_revision":%d,"schedules":[],"reason":"clear"}`, assigned.Revision))
	scheduled := read(f.root)
	if scheduled.Revision != assigned.Revision+1 || len(scheduled.Schedules) != 1 || scheduled.Schedules[0].Location != "Lab" ||
		scheduled.Schedules[0].StartPeriod == nil || *scheduled.Schedules[0].StartPeriod != 2 || len(scheduled.Schedules[0].Weeks) != 2 {
		t.Fatal(scheduled)
	}
	next := decode[catalog.CourseClass](t, f.root.do("PUT", teachers, fmt.Sprintf(`{"expected_revision":%d,"assignments":[]}`, scheduled.Revision), 200))
	last := decode[catalog.CourseClass](t, f.root.do("PUT", schedules, fmt.Sprintf(`{"expected_revision":%d,"schedules":[]}`, next.Revision), 200))
	if next.Revision != scheduled.Revision+1 || last.Revision != next.Revision+1 || len(last.Schedules)+len(last.Teachers) != 0 {
		t.Fatal(next, last)
	}
}
