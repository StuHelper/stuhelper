package db_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCatalog(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	cfg := app.Config{DatabaseURL: d.Owner, RuntimeRole: d.Role, DevSeed: true, Origins: "http://localhost"}
	if err := app.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	owner, err := app.Open(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if _, err = owner.Exec(ctx, app.PrintGrants(cfg)); err != nil {
		t.Fatal(err)
	}
	runtime, err := app.Open(ctx, d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	var ok bool
	if err = runtime.QueryRow(ctx, "SELECT NOT rolsuper AND NOT rolcreatedb AND NOT rolcreaterole AND rolname=$1 FROM pg_roles WHERE rolname=current_user", d.Role).Scan(&ok); err != nil || !ok {
		t.Fatal("unexpected role", err)
	}

	// Indexes inherit privileges from their parent. Include them in the inventory.
	rows, err := runtime.Query(ctx, `
 SELECT DISTINCT n.nspname||'.'||coalesce(parent.relname,c.relname),coalesce(parent.oid,c.oid),c.relkind::text
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 LEFT JOIN pg_index i ON i.indexrelid=c.oid LEFT JOIN pg_class parent ON parent.oid=i.indrelid
 WHERE n.nspname=ANY($1) AND c.relkind IN ('r','p','v','m','f','i','I','S')
 UNION ALL
 SELECT n.nspname||'.'||p.proname||'('||replace(oidvectortypes(p.proargtypes),', ',',')||')',p.oid,'function'
 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname=ANY($1)`, db.Schemas)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	expected := map[string]db.GrantSpec{}
	for _, g := range db.Grants {
		expected[g.Object] = g
	}
	seen := map[string]bool{}
	for rows.Next() {
		var name, kind string
		var oid uint32
		if err = rows.Scan(&name, &oid, &kind); err != nil {
			t.Fatal(err)
		}
		g, known := expected[name]
		if !known {
			t.Errorf("unclassified %s %s", name, kind)
			continue
		}
		seen[name] = true
		fn, rights := "has_table_privilege", "SELECT INSERT UPDATE DELETE TRUNCATE REFERENCES TRIGGER MAINTAIN"
		switch kind {
		case "S":
			fn, rights = "has_sequence_privilege", "USAGE SELECT UPDATE"
		case "function":
			fn, rights = "has_function_privilege", "EXECUTE"
		}
		for _, right := range strings.Fields(rights) {
			if err = runtime.QueryRow(ctx, "SELECT "+fn+"($1::oid,$2)", oid, right).Scan(&ok); err != nil || ok != strings.Contains(g.Rights, right) {
				t.Errorf("%s %s=%t %v", name, right, ok, err)
			}
		}
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	for name := range expected {
		if !seen[name] {
			t.Errorf("missing %s", name)
		}
	}
	if err = owner.QueryRow(ctx, `SELECT EXISTS(SELECT FROM pg_default_acl a JOIN pg_namespace n ON a.defaclnamespace=n.oid,
 LATERAL aclexplode(a.defaclacl) x WHERE n.nspname='core' AND x.grantee=$1::regrole AND x.privilege_type='SELECT')
 AND (SELECT count(*) FROM pg_namespace WHERE nspname=ANY($2))=5`, d.Role, db.Schemas).Scan(&ok); err != nil || !ok {
		t.Fatal("defaults", err)
	}
	if _, err = runtime.Exec(ctx, `INSERT INTO platform.audit_logs(actor_id,action,target_type,target_id,after_value,reason)
 SELECT id,'test','policy','site.registration_enabled','true','test' FROM identity.users WHERE role='admin'`); err != nil {
		t.Fatal(err)
	}
	if err = runtime.QueryRow(ctx, "SELECT count(*)=1 FROM platform.audit_logs").Scan(&ok); err != nil || !ok {
		t.Fatal(err)
	}
	for _, q := range []string{"UPDATE platform.audit_logs SET reason='changed'", "DELETE FROM platform.audit_logs", "TRUNCATE platform.audit_logs"} {
		_, err = runtime.Exec(ctx, q)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Fatalf("expected 42501: %s %v", q, err)
		}
	}
	checkDefaults(t, owner, cfg)
	t.Logf("PG18: %d classified objects, append-only audit verified", len(seen))
}

// These probes check PostgreSQL's future-object defaults. The role matrix above
// is tested separately against every relation produced by actual migrations.
func checkDefaults(t *testing.T, owner *pgxpool.Pool, cfg app.Config) {
	ctx := t.Context()
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Error(err)
		}
	}()
	exec := func(q string) {
		t.Helper()
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for _, schema := range db.Schemas {
		exec(fmt.Sprintf(`CREATE TABLE %[1]s.grant_probe(id int);
 CREATE SEQUENCE %[1]s.grant_serial;
 CREATE FUNCTION %[1]s.grant_func() RETURNS int LANGUAGE sql AS 'SELECT 1'`, schema))
	}
	for pass := 1; pass <= 2; pass++ {
		if pass == 2 {
			exec(app.PrintGrants(cfg))
		}
		var public int
		if err := tx.QueryRow(ctx, `WITH objects AS (
 SELECT coalesce(relacl,acldefault(CASE WHEN relkind='S' THEN 's' ELSE 'r' END::"char",relowner)) acl
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE nspname=ANY($1) AND relkind IN ('r','p','v','m','f','S')
 UNION ALL SELECT coalesce(proacl,acldefault('f',proowner))
 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE nspname=ANY($1))
 SELECT count(*) FROM objects,LATERAL aclexplode(acl) x WHERE grantee=0`, db.Schemas).Scan(&public); err != nil || public != 0 {
			t.Fatalf("pass %d PUBLIC privileges=%d err=%v", pass, public, err)
		}
		for _, s := range db.Schemas {
			var read, other bool
			err := tx.QueryRow(ctx, `SELECT has_table_privilege($1,$2,'SELECT'),
 has_table_privilege($1,$2,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER,MAINTAIN')
 OR has_sequence_privilege($1,$3,'SELECT,USAGE,UPDATE') OR has_function_privilege($1,$4,'EXECUTE')`,
				cfg.RuntimeRole, s+".grant_probe", s+".grant_serial", s+".grant_func()").Scan(&read, &other)
			if err != nil || read != (s == "core") || other {
				t.Errorf("pass %d %s SELECT=%t other=%t %v", pass, s, read, other, err)
			}
		}
	}
}
