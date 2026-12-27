package db_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCatalog(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	builder := app.New()
	cfg := app.Config{StorageRoot: t.TempDir(), DatabaseURL: d.Owner, RuntimeRole: d.Role, DevSeed: true, Origins: "http://localhost"}
	if err := builder.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	conf, err := pgxpool.ParseConfig(d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	conf.ConnConfig.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) {
		if n.Severity == "WARNING" {
			t.Errorf("grants warning %s: %s", n.Code, n.Message)
		}
	}
	sql := builder.PrintGrants(cfg)
	if !strings.HasPrefix(sql, "BEGIN;\n") || !strings.HasSuffix(sql, "COMMIT;\n") {
		t.Fatal("grant transaction missing")
	}
	owner, err := pgxpool.NewWithConfig(ctx, conf)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if _, err = owner.Exec(ctx, sql); err != nil {
		t.Fatal(err)
	}
	runtime, err := app.Open(ctx, d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()

	if err = app.New().VerifyCatalogGrants(ctx, runtime, d.Role); err != nil {
		t.Fatal(err)
	}
	if err = testpg.VerifyAuditImmutability(ctx, runtime); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err = owner.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM pg_default_acl a JOIN pg_namespace n ON a.defaclnamespace=n.oid,
 LATERAL aclexplode(a.defaclacl) x WHERE n.nspname='core' AND x.grantee=$1::regrole AND x.privilege_type='SELECT')
 AND (SELECT count(*) FROM pg_namespace WHERE nspname=ANY($2))=5`, d.Role, db.Schemas).Scan(&ok); err != nil || !ok {
		t.Fatal("defaults", err)
	}
	if _, err = runtime.Exec(ctx, `INSERT INTO platform.audit_logs(actor_id,action,target_type,target_id,after_value,reason)
 SELECT id,'test','policy','site.registration_enabled','true','test' FROM identity.users WHERE username='admin'`); err != nil {
		t.Fatal(err)
	}
	if err = runtime.QueryRow(ctx, "SELECT count(*)=1 FROM platform.audit_logs").Scan(&ok); err != nil || !ok {
		t.Fatal(err)
	}
	for _, grant := range []string{"USAGE ON SCHEMA identity", "USAGE ON SCHEMA extensions", "EXECUTE ON FUNCTION extensions.similarity(text,text)", "SELECT (username) ON identity.users"} {
		if _, err = owner.Exec(ctx, "GRANT "+grant+" TO PUBLIC"); err != nil {
			t.Fatal(err)
		}
		if err = db.VerifyCatalog(ctx, runtime, d.Role); err == nil || !strings.Contains(err.Error(), "PUBLIC privileges") {
			t.Fatalf("missed PUBLIC %s: %v", grant, err)
		}
		if _, err = owner.Exec(ctx, "REVOKE "+grant+" FROM PUBLIC"); err != nil {
			t.Fatal(err)
		}
	}
	// Duplicate GrantSpec must be rejected rather than silently overriding core rights.
	dup := db.GrantSpec{Kind: "TABLE", Object: "platform.audit_logs", Rights: "SELECT, INSERT, UPDATE"}
	if err = db.VerifyCatalog(ctx, runtime, d.Role, dup); err == nil || !strings.Contains(err.Error(), "duplicate grant specification") {
		t.Fatalf("expected duplicate grant rejection, got %v", err)
	}
	// Column-level UPDATE grant must be caught read-only, and VerifyAuditImmutability must roll back any successful probe.
	who := pgx.Identifier{d.Role}.Sanitize()
	if _, err = owner.Exec(ctx, "GRANT CREATE ON SCHEMA core TO "+who); err != nil {
		t.Fatal(err)
	}
	if err = db.VerifyCatalog(ctx, runtime, d.Role); err == nil || !strings.Contains(err.Error(), "schema privilege mismatch") {
		t.Fatalf("missed CREATE: %v", err)
	}
	if _, err = owner.Exec(ctx, "REVOKE CREATE ON SCHEMA core FROM "+who); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, "GRANT UPDATE (reason) ON platform.audit_logs TO "+who); err != nil {
		t.Fatal(err)
	}
	if err = db.VerifyCatalog(ctx, runtime, d.Role); err == nil || !strings.Contains(err.Error(), "column privilege leak") {
		t.Fatalf("expected column privilege leak error, got %v", err)
	}
	if err = testpg.VerifyAuditImmutability(ctx, runtime); err == nil {
		t.Fatal("expected immutability probe failure under column UPDATE grant")
	}
	var reason string
	if err = runtime.QueryRow(ctx, "SELECT reason FROM platform.audit_logs").Scan(&reason); err != nil || reason != "test" {
		t.Fatalf("audit row mutated despite rollback guard: reason=%q err=%v", reason, err)
	}
	if _, err = owner.Exec(ctx, "REVOKE UPDATE (reason) ON platform.audit_logs FROM "+who); err != nil {
		t.Fatal(err)
	}
	if err = db.VerifyCatalog(ctx, runtime, d.Role); err != nil {
		t.Fatal(err)
	}
	if err = testpg.VerifyAuditImmutability(ctx, runtime); err != nil {
		t.Fatal(err)
	}
	checkWikiRevisionGrants(t, owner, runtime, d.Role)
	checkDefaults(t, owner, cfg)
	t.Logf("PG18: %d classified objects, append-only audit verified", len(db.Grants))
}

func checkWikiRevisionGrants(t *testing.T, owner, runtime *pgxpool.Pool, role string) {
	t.Helper()
	ctx := t.Context()
	who := pgx.Identifier{role}.Sanitize()
	check := func(want bool) {
		t.Helper()
		if ok, err := sqlc.New(runtime).CheckRuntimeRole(ctx, role); err != nil || ok != want {
			t.Fatalf("runtime role check = %t, want %t: %v", ok, want, err)
		}
		if err := app.New().VerifyCatalogGrants(ctx, runtime, role); (err == nil) != want {
			t.Fatalf("catalog check, want valid=%t: %v", want, err)
		}
	}
	check(true)
	for _, right := range []string{"SELECT", "INSERT", "UPDATE", "UPDATE (markdown)", "DELETE", "TRUNCATE"} {
		add := "GRANT " + right + " ON core.wiki_revisions TO " + who
		remove := "REVOKE " + right + " ON core.wiki_revisions FROM " + who
		missing := right == "SELECT" || right == "INSERT"
		if missing {
			add, remove = remove, add
		}
		if _, err := owner.Exec(ctx, add); err != nil {
			t.Fatal(err)
		}
		check(false)
		if !missing {
			if err := testpg.VerifyAuditImmutability(ctx, runtime); err == nil || !strings.Contains(err.Error(), "core.wiki_revisions") {
				t.Fatalf("missed %s: %v", right, err)
			}
		}
		if _, err := owner.Exec(ctx, remove); err != nil {
			t.Fatal(err)
		}
	}
	check(true)
}

// These probes check PostgreSQL's future-object defaults. The role matrix above
// is tested separately against every relation produced by actual migrations.
func checkDefaults(t *testing.T, owner *pgxpool.Pool, cfg app.Config) {
	ctx := t.Context()
	// PrintGrants manages its own transaction. The disposable database owns
	// these probes and is dropped by testpg after the test.
	exec := func(q string) {
		t.Helper()
		if _, err := owner.Exec(ctx, q); err != nil {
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
			exec(app.New().PrintGrants(cfg))
		}
		var public int
		if err := owner.QueryRow(ctx, `WITH objects AS (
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
			err := owner.QueryRow(ctx, `SELECT has_table_privilege($1,$2,'SELECT'),
 has_table_privilege($1,$2,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER,MAINTAIN')
 OR has_sequence_privilege($1,$3,'SELECT,USAGE,UPDATE') OR has_function_privilege($1,$4,'EXECUTE')`,
				cfg.RuntimeRole, s+".grant_probe", s+".grant_serial", s+".grant_func()").Scan(&read, &other)
			if err != nil || read || other {
				t.Errorf("pass %d %s SELECT=%t other=%t %v", pass, s, read, other, err)
			}
		}
	}
}

func TestMain(m *testing.M) { testpg.Run(m) }
