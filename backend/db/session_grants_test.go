package db_test

import (
	"io/fs"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestSessionUpgradeAndGrants(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	owner := grantPool(t, d.Owner)
	conn := stdlib.OpenDBFromPool(owner)
	defer func() { _ = conn.Close() }()
	files, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	g, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.UpTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	grantExec(t, owner, `INSERT INTO identity.users(username,display_name,password_hash) VALUES('local_user','Local','x'),('sso_user','SSO',NULL);
 INSERT INTO identity.sessions(user_id,token_hash,csrf_token,expires_at) SELECT id,sha256(username::bytea),'csrf',now()+interval '12 hours' FROM identity.users;
 INSERT INTO identity.sessions(user_id,token_hash,csrf_token,expires_at,auth_kind,client_kind,refresh_token_hash,refresh_expires_at,token_family_id)
 SELECT id,sha256('bearer'),'',now()+interval '30 minutes','bearer','native',sha256('refresh'),now()+interval '30 days',uuidv7() FROM identity.users WHERE username='sso_user'`)
	if _, err = g.UpTo(ctx, 17); err != nil {
		t.Fatal(err)
	}
	grantCheck(t, owner, `SELECT count(*)=3 AND count(*) FILTER(WHERE g.revoked_at IS NULL AND s.revoked_at IS NULL AND g.absolute_until=s.expires_at)=1 AND bool_and(g.phone_auth_at IS NULL) FROM identity.session_grants g JOIN identity.sessions s USING(grant_id)`)
	grantCheck(t, owner, `SELECT reloptions @> ARRAY['fillfactor=85'] AND NOT EXISTS(SELECT FROM pg_indexes WHERE schemaname='identity' AND tablename='session_grants' AND indexdef ~ 'idle_until|last_active_at') FROM pg_class WHERE oid='identity.session_grants'::regclass`)
	if _, err = g.Down(ctx); err != nil {
		t.Fatal(err)
	}
	grantCheck(t, owner, `SELECT to_regclass('identity.session_grants') IS NULL AND count(*)=3 FROM identity.sessions`)
	b := app.New()
	cfg := app.Config{RuntimeRole: d.Role, DatabaseURL: d.Owner}
	if err = b.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	grantExec(t, owner, b.PrintGrants(cfg))
	runtime := grantPool(t, d.Runtime)
	if err = b.VerifyCatalogGrants(ctx, runtime, d.Role); err != nil {
		t.Fatal(err)
	}
}
