package db_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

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
	var probes []db.GrantSpec
	for _, schema := range db.Schemas {
		probes = append(probes,
			db.GrantSpec{Kind: "TABLE", Object: schema + ".grant_probe"},
			db.GrantSpec{Kind: "SEQUENCE", Object: schema + ".grant_serial"},
			db.GrantSpec{Kind: "FUNCTION", Object: schema + ".grant_func()"},
		)
		exec(fmt.Sprintf(`CREATE TABLE %[1]s.grant_probe(id int);
 CREATE SEQUENCE %[1]s.grant_serial;
 CREATE FUNCTION %[1]s.grant_func() RETURNS int LANGUAGE sql AS 'SELECT 1'`, schema))
	}
	for pass := 1; pass <= 2; pass++ {
		if pass == 2 {
			exec(db.PrintGrants(cfg.RuntimeRole, probes...))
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

func grantPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	p, err := app.Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func grantExec(t *testing.T, p *pgxpool.Pool, query string) {
	t.Helper()
	if _, err := p.Exec(t.Context(), query); err != nil {
		t.Fatal(err)
	}
}

func grantCheck(t *testing.T, p *pgxpool.Pool, query string) {
	t.Helper()
	var ok bool
	if err := p.QueryRow(t.Context(), query).Scan(&ok); err != nil || !ok {
		t.Fatalf("check failed: %s: %v", query, err)
	}
}

func grantReject(t *testing.T, p *pgxpool.Pool, query, code string) {
	t.Helper()
	_, err := p.Exec(t.Context(), query)
	var pgerr *pgconn.PgError
	if !errors.As(err, &pgerr) || pgerr.Code != code {
		t.Fatalf("expected SQLSTATE %s: %v", code, err)
	}
}

func TestCatalogSingleConnectionAndTriggers(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	cfg := app.Config{DatabaseURL: d.Owner, RuntimeRole: d.Role}
	b := app.New()
	if err := b.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	owner := grantPool(t, d.Owner)
	grantExec(t, owner, b.PrintGrants(cfg))

	runtimeConfig, err := pgxpool.ParseConfig(d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	runtimeConfig.MaxConns = 1
	runtime, err := pgxpool.NewWithConfig(ctx, runtimeConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()

	timeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := b.VerifyCatalogGrants(timeout, runtime, d.Role); err != nil {
		t.Fatal(err)
	}
	grantCheck(t, runtime, `SELECT count(*)=7 AND bool_and(NOT has_function_privilege(p.oid,'EXECUTE'))
 FROM pg_proc p WHERE p.pronamespace IN ('core'::regnamespace,'platform'::regnamespace)
 AND p.prorettype='trigger'::regtype`)
}

func TestMigrationReviewStatsAndConstraints(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	cfg := app.Config{DatabaseURL: d.Owner, RuntimeRole: d.Role}
	b := app.New()
	if err := b.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	owner := grantPool(t, d.Owner)
	grantExec(t, owner, b.PrintGrants(cfg))
	runtime := grantPool(t, d.Runtime)

	// Verify sync_review_target_stats updates rated_count even when recommendation_sum is unchanged.
	grantExec(t, owner, `
INSERT INTO identity.users(username,display_name) VALUES ('reviewer','Reviewer');
INSERT INTO core.schools(slug,name) VALUES ('test','Test');
INSERT INTO core.teachers(school_id,short_code,name) SELECT id,'1000000000','Teacher' FROM core.schools;
INSERT INTO core.courses(school_id,short_code,name) SELECT id,'2000000000','Course' FROM core.schools;
INSERT INTO core.terms(school_id,code,name,starts_on,ends_on)
 SELECT id,'winter','Winter','2025-01-01','2025-06-01' FROM core.schools;
INSERT INTO core.reviews(short_code,school_id,kind,target_kind,target_id,term_id,author_id,state,body,enrollment_status,ratings)
 SELECT x.code,c.school_id,'course','course',c.id,m.id,u.id,x.state,'course body','enrolled',
    jsonb_build_object('recommendation',x.points,'quality',4,'difficulty',3,'workload',2,'grading',1)
 FROM core.courses c,core.terms m,identity.users u,
      (VALUES ('4000000001','published',4),('4000000002','hidden',2),('4000000003','hidden',2)) x(code,state,points);
INSERT INTO core.review_teachers(review_id,teacher_id) SELECT r.id,t.id FROM core.reviews r,core.teachers t WHERE r.kind='course';
INSERT INTO core.reviews(short_code,school_id,kind,target_kind,target_id,author_id,state,body,ratings)
 SELECT '3000000001',t.school_id,'mentor','teacher',t.id,u.id,'published','mentor body','{}' FROM core.teachers t,identity.users u;`)
	const swap = `UPDATE core.reviews SET state=CASE WHEN state='published' THEN 'hidden' ELSE 'published' END
 WHERE short_code IN ('3000000001','4000000001','4000000002','4000000003')`
	grantCheck(t, runtime, `SELECT (review_count,rated_count,recommendation_sum)=(2,1,4) FROM core.review_target_stats WHERE target_kind='teacher'`)
	grantExec(t, runtime, swap)
	grantCheck(t, runtime, `SELECT (review_count,rated_count,recommendation_sum)=(2,2,4) FROM core.review_target_stats WHERE target_kind='teacher'`)
	grantExec(t, runtime, swap)
	grantCheck(t, runtime, `SELECT (review_count,rated_count,recommendation_sum)=(2,1,4) FROM core.review_target_stats WHERE target_kind='teacher'`)

	// Verify teacher image dimension constraints and role revision constraint.
	grantExec(t, owner, `
INSERT INTO core.teacher_homepage_sites(school_id,code,name,base_url) SELECT id,'site','Site','https://example.test' FROM core.schools;
INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,state)
 SELECT id,'local','blobs/aa/'||id,repeat('a',64),8,8,'image/png','ready' FROM (SELECT uuidv7() id) b;
INSERT INTO core.media_assets(blob_id,purpose,filename,mime_type,size_bytes,sha256,state)
 SELECT id,'teacher_homepage_image','photo.png',mime_type,size_bytes,sha256,'active' FROM core.media_blobs;
INSERT INTO core.teacher_homepage_profiles(school_id,site_id,source_key,source_url,name,photo_asset_id,photo_width,photo_height)
 SELECT s.school_id,s.id,'test','https://example.test/test','Teacher',a.id,64,48 FROM core.teacher_homepage_sites s,core.media_assets a;`)
	grantReject(t, runtime, "UPDATE core.teacher_homepage_profiles SET photo_height=NULL", "23514")
	grantExec(t, runtime, "INSERT INTO platform.roles(code) VALUES ('course_admin')")
	grantCheck(t, runtime, "SELECT revision=1 FROM platform.roles WHERE code='course_admin'")
	grantReject(t, runtime, "UPDATE platform.roles SET revision=0 WHERE code='course_admin'", "23514")
}

func TestMigrationCleanupIndexes(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	owner := grantPool(t, d.Owner)
	b := app.New()
	cfg := app.Config{DatabaseURL: d.Owner, RuntimeRole: d.Role}
	if err := b.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	grantExec(t, owner, b.PrintGrants(cfg))
	runtime := grantPool(t, d.Runtime)
	grantCheck(t, runtime, `SELECT pg_get_indexdef('identity.sessions_effective_expiry'::regclass) LIKE '%COALESCE(refresh_expires_at, expires_at), id)'
 AND pg_get_indexdef('platform.feedback_attachments_message'::regclass,1,true)='message_id'`)
	grantExec(t, runtime, `
INSERT INTO identity.users(username,display_name) VALUES ('cleanup','Cleanup');
WITH fixture_grants AS (INSERT INTO identity.session_grants(user_id,idle_until,absolute_until) SELECT id,now()+interval '30 days',now()+interval '90 days' FROM identity.users RETURNING grant_id,user_id)
 INSERT INTO identity.sessions(grant_id,id,user_id,token_hash,csrf_token,expires_at)
 SELECT (SELECT grant_id FROM fixture_grants WHERE user_id=u.id),lpad(i::text,32,'0')::uuid,u.id,convert_to('cookie'||i,'UTF8'),'cookie',now()-interval '10 days'
 FROM identity.users u,generate_series(1,1001) i;
WITH fixture_grants AS (INSERT INTO identity.session_grants(user_id,idle_until,absolute_until) SELECT id,now()+interval '30 days',now()+interval '90 days' FROM identity.users RETURNING grant_id,user_id)
 INSERT INTO identity.sessions(grant_id,user_id,token_hash,csrf_token,auth_kind,expires_at,refresh_token_hash,refresh_expires_at,token_family_id)
 SELECT (SELECT grant_id FROM fixture_grants WHERE user_id=u.id),u.id,convert_to(kind,'UTF8'),kind,'bearer',now()-interval '20 days',convert_to(kind,'UTF8'),now()+remaining,uuidv7()
 FROM identity.users u,(VALUES ('expired',interval '-8 days'),('active',interval '1 day')) v(kind,remaining);`)
	q := sqlc.New(runtime)
	if n, err := q.ExpireSessions(ctx); err != nil || n != 1000 {
		t.Fatalf("first batch = %d: %v", n, err)
	}
	grantCheck(t, runtime, `SELECT count(*)=3 AND count(*) FILTER(WHERE csrf_token='cookie'
 AND id='00000000-0000-0000-0000-000000001001')=1 FROM identity.sessions`)
	if n, err := q.ExpireSessions(ctx); err != nil || n != 2 {
		t.Fatalf("second batch = %d: %v", n, err)
	}
	grantCheck(t, runtime, "SELECT count(*)=1 AND bool_and(csrf_token='active') FROM identity.sessions")
	grantExec(t, runtime, `
INSERT INTO platform.feedback_tickets(ticket_no,source,subject,reporter_id)
 SELECT 'FB000000000001','web','Test',id FROM identity.users;
INSERT INTO platform.feedback_messages(ticket_id,direction,body)
 SELECT id,'inbound','Test'||n FROM platform.feedback_tickets,generate_series(1,3) n;
INSERT INTO platform.feedback_attachments(ticket_id,message_id,filename,mime_type,size_bytes,status)
 SELECT ticket_id,id,'test.txt','text/plain',1,'rejected' FROM platform.feedback_messages;
DELETE FROM platform.feedback_tickets;`)
	grantCheck(t, runtime, `SELECT NOT EXISTS(SELECT FROM platform.feedback_messages)
 AND NOT EXISTS(SELECT FROM platform.feedback_attachments)`)
}
