package favorites

import (
	"errors"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestFavoriteAliasesHoldSchoolShare(t *testing.T) {
	ctx := t.Context()
	f := testdb.Open(t, appcore.New(nil), appcore.Config{}, nil)
	var sid string
	if err := f.Owner.QueryRow(ctx, "INSERT INTO core.schools(slug,name) VALUES('test','Test') RETURNING id::text").Scan(&sid); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"course", "teacher"} {
		table := pgx.Identifier{"core", kind + "s"}.Sanitize()
		var canonical, alias string
		if err := f.Owner.QueryRow(ctx, "INSERT INTO "+table+"(school_id,short_code,name) VALUES ($1,'9000000001','New') RETURNING id::text", sid).Scan(&canonical); err != nil {
			t.Fatal(err)
		}
		if err := f.Owner.QueryRow(ctx, "INSERT INTO "+table+"(school_id,short_code,name,status,canonical_id) VALUES ($1,'9000000002','Old','merged',$2) RETURNING id::text", sid, canonical).Scan(&alias); err != nil {
			t.Fatal(err)
		}
		tx, err := f.Runtime.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		target := FavoriteTarget{Kind: kind, Target: alias}
		if err := target.canonical(ctx, tx); err != nil || target.Target != canonical {
			t.Fatal(target, err)
		}
		// FOR NO KEY UPDATE is the exact lock used by appcore catalog moves.
		_, err = f.Owner.Exec(ctx, "SELECT id FROM core.schools WHERE id=$1 FOR NO KEY UPDATE NOWAIT", sid)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
			t.Fatalf("%s: merge did not wait for the school: %v", kind, err)
		}
		if err := tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
func TestExportedFavoriteRoutes(t *testing.T) {
	for kind, want := range map[string]string{"course": "/courses/123", "teacher": "/teachers/123", "resource": "/resources/123", "post": "/community/posts/123", "wiki": "/schools/east/wiki/p/123", "review": "/reviews/123"} {
		if got := resolveFavoriteRoute(kind, "east", "123"); got != want {
			t.Fatal(kind, got)
		}
	}
}
