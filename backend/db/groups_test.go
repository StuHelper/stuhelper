package db_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

type groupsSchema struct {
	exact     string
	canonical string
}

func TestGroupsPreModerationStateUpgrade(t *testing.T) {
	fresh := checkGroupsUpgrade(t, 0, false)
	for _, tc := range []struct {
		name    string
		version int64
		interim bool
	}{
		{"v1", 9, false},
		{"v14", 14, false},
		{"v14_with_edited_init", 14, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkGroupsUpgrade(t, tc.version, tc.interim)
			if tc.interim {
				if got.canonical != fresh.canonical {
					t.Fatalf("interim groups schema differs from fresh install:\n%s\nwant:\n%s", got.canonical, fresh.canonical)
				}
				return
			}
			if got.exact != fresh.exact {
				t.Fatalf("groups schema differs from fresh install:\n%s\nwant:\n%s", got.exact, fresh.exact)
			}
		})
	}
}

func checkGroupsUpgrade(t *testing.T, version int64, interim bool) groupsSchema {
	t.Helper()
	files, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	d := testpg.New(t)
	owner := grantPool(t, d.Owner)
	conn := stdlib.OpenDBFromPool(owner)
	defer func() { _ = conn.Close() }()
	provider := func(src fs.FS, opts ...goose.ProviderOption) *goose.Provider {
		t.Helper()
		g, err := goose.NewProvider(goose.DialectPostgres, conn, src, opts...)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	if interim {
		// Reproduce the interim 00001 layout where pre_moderation_state existed from v1.
		const init = "00001_init_schemas.sql"
		src, err := fs.ReadFile(files, init)
		if err != nil {
			t.Fatal(err)
		}
		const table = "CREATE TABLE core.groups ("
		before, groups, found := strings.Cut(string(src), table)
		if !found {
			t.Fatal("missing groups table")
		}
		groups = strings.Replace(groups, "decision_reason text",
			`pre_moderation_state text NOT NULL DEFAULT '' CHECK (pre_moderation_state IN ('','published','archived')),
    decision_reason text`, 1)
		edited := fstest.MapFS{init: {Data: []byte(before + table + groups)}}
		if _, err = provider(edited).Up(ctx); err != nil {
			t.Fatal(err)
		}
	}
	b := app.New()
	cfg := app.Config{DatabaseURL: d.Owner, RuntimeRole: d.Role}
	if version > 0 {
		g := provider(files)
		if _, err := g.UpTo(ctx, version); err != nil {
			t.Fatal(err)
		}
		if v, err := g.GetDBVersion(ctx); err != nil || v != version {
			t.Fatalf("starting version %d: %v", v, err)
		}
		role := pgx.Identifier{d.Role}.Sanitize()
		grantExec(t, owner, "GRANT USAGE ON SCHEMA core TO "+role)
		grantExec(t, owner, "GRANT SELECT, INSERT, UPDATE ON core.groups TO "+role)
		grantExec(t, owner, "GRANT SELECT ON core.visible_groups TO "+role)
	} else if err := b.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	var id string
	err = owner.QueryRow(ctx, `WITH s AS (INSERT INTO core.schools(slug,name) VALUES ('east','East') RETURNING id),
 u AS (INSERT INTO identity.users(username,display_name) VALUES ('owner','Owner') RETURNING id)
 INSERT INTO core.groups(short_code,school_id,creator_id,owner_id,kind,name)
 SELECT '1234567890',s.id,u.id,u.id,'study','Legacy' FROM s,u RETURNING id::text`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if interim {
		grantExec(t, owner, "UPDATE core.groups SET state='hidden', pre_moderation_state='archived'")
	} else if version > 0 {
		_, err := sqlc.New(owner).LockGroup(ctx, id)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42703" {
			t.Fatalf("expected missing column before upgrade, got %v", err)
		}
	}
	if err := b.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	grantCheck(t, owner, "SELECT EXISTS (SELECT FROM goose_db_version WHERE version_id=15 AND is_applied)")
	runtime := grantPool(t, d.Runtime)
	if version > 0 {
		// Existing role grants must survive migration even before reapplying PrintGrants.
		grantCheck(t, runtime, `SELECT has_table_privilege('core.groups','SELECT')
 AND has_table_privilege('core.groups','UPDATE')
 AND has_table_privilege('core.visible_groups','SELECT')`)
	}
	grantExec(t, owner, b.PrintGrants(cfg))
	if err := b.VerifyCatalogGrants(ctx, runtime, d.Role); err != nil {
		t.Fatal(err)
	}
	q := sqlc.New(runtime)
	checkLock := func(state, previous string) {
		t.Helper()
		g, err := q.LockGroup(ctx, id)
		if err != nil || g.State != state || g.PreModerationState != previous || g.Name != "Legacy" {
			t.Fatalf("LockGroup: state=%q previous=%q name=%q: %v", g.State, g.PreModerationState, g.Name, err)
		}
	}
	if interim {
		checkLock("hidden", "archived")
		if _, err := q.TransitionGroupState(ctx, sqlc.TransitionGroupStateParams{ID: id, State: "published"}); err != nil {
			t.Fatal(err)
		}
	}
	checkLock("published", "")
	grantCheck(t, runtime, `SELECT school_slug='east' AND campus_slug=''
 FROM core.visible_groups WHERE short_code='1234567890'`)
	openGroups, err := q.ListOpenSchoolGroups(ctx, sqlc.ListOpenSchoolGroupsParams{School: "east", PageSize: 10})
	if err != nil || len(openGroups) != 1 || openGroups[0].ShortCode != "1234567890" {
		t.Fatalf("ListOpenSchoolGroups: got %+v, err=%v", openGroups, err)
	}
	grantReject(t, owner, "UPDATE core.groups SET pre_moderation_state='hidden'", "23514")
	grantReject(t, owner, "UPDATE core.groups SET pre_moderation_state=NULL", "23502")
	if _, err := q.TransitionGroupState(ctx, sqlc.TransitionGroupStateParams{ID: id, State: "hidden"}); err != nil {
		t.Fatal(err)
	}
	// Re-execute the SQL itself, even though Goose already recorded 00015.
	if _, err := provider(files, goose.WithDisableVersioning(true)).ApplyVersion(ctx, 15, true); err != nil {
		t.Fatal(err)
	}
	checkLock("hidden", "published")
	grantCheck(t, runtime, "SELECT NOT EXISTS (SELECT FROM core.visible_groups)")
	grantCheck(t, owner, "SELECT NOT EXISTS (SELECT FROM pg_attribute WHERE attrelid='core.groups'::regclass AND attisdropped)")

	snapshot := func() groupsSchema {
		t.Helper()
		var s groupsSchema
		err := owner.QueryRow(ctx, `SELECT
 jsonb_build_array(
  (SELECT jsonb_agg(ARRAY[table_name,column_name,data_type,is_nullable,column_default,generation_expression] ORDER BY table_name,ordinal_position)
   FROM information_schema.columns WHERE table_schema='core' AND table_name IN ('groups','visible_groups')),
  (SELECT jsonb_object_agg(conname,pg_get_constraintdef(oid)) FROM pg_constraint WHERE conrelid='core.groups'::regclass),
  pg_get_viewdef('core.visible_groups'::regclass))::text,
 jsonb_build_array(
  (SELECT jsonb_agg(ARRAY[column_name,data_type,is_nullable,column_default,generation_expression] ORDER BY column_name)
   FROM information_schema.columns WHERE table_schema='core' AND table_name='groups'),
  (SELECT jsonb_object_agg(conname,pg_get_constraintdef(oid)) FROM pg_constraint WHERE conrelid='core.groups'::regclass))::text`).Scan(&s.exact, &s.canonical)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	got := snapshot()

	if version == 0 {
		// Verify Down does not drop core.visible_groups or strip runtime SELECT grants, and Up restores cleanly.
		g := provider(files)
		if _, err := g.DownTo(ctx, 14); err != nil {
			t.Fatal(err)
		}
		grantCheck(t, runtime, "SELECT has_table_privilege('core.visible_groups','SELECT')")
		if _, err := q.LockGroup(ctx, id); err == nil {
			t.Fatal("expected LockGroup to fail after 00015 Down")
		}
		if _, err := g.Up(ctx); err != nil {
			t.Fatal(err)
		}
		if restored := snapshot(); restored.exact != got.exact {
			t.Fatalf("schema differs after 00015 Down/Up:\n%s\nwant:\n%s", restored.exact, got.exact)
		}
	}
	return got
}
