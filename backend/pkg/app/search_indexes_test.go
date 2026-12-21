package app

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHybridSearchIndexes(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	// With empty tables the browse indexes win on cost even for selective searches.
	f.exec(`INSERT INTO core.community_posts(short_code,school_id,author_id,state,zone,channel,title,body)
 SELECT (9000000000+i)::text,s.id,u.id,'published','square','campus','Campus','News'
 FROM generate_series(1,512) i,core.schools s,identity.users u WHERE s.slug='east' AND u.username='member';
 INSERT INTO core.resources(short_code,school_id,course_id,uploader_id,category_id,title,origin_kind,state)
 SELECT (9000000000+i)::text,c.school_id,c.id,u.id,k.id,'Notes','original','published'
 FROM generate_series(1,512) i,core.courses c,identity.users u,core.resource_categories k
 WHERE c.course_code='MATH101' AND u.username='member' AND k.school_id=c.school_id AND k.slug='slides';
 WITH v AS (INSERT INTO core.resource_versions(resource_id,version_no,state,category_id,title,origin_kind)
 SELECT id,1,state,category_id,title,origin_kind FROM core.resources WHERE title='Notes' RETURNING id,resource_id)
 UPDATE core.resources r SET active_version_id=v.id FROM v WHERE r.id=v.resource_id`)
	f.exec("VACUUM ANALYZE core.community_posts, core.resources")
	m := f.member
	ctx := t.Context()
	// Prepared statements are session-local. Inspect the actual list requests on one connection.
	cfg := m.api.Pool().Config()
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m.api, err = New().Build(m.api.Config(), pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, table string
		indexes     []string
	}{
		{posts, "visible_community_posts p", []string{"community_posts_tokens", "community_posts_trgm", "community_posts_fts"}},
		{"schools/east/resources", "visible_resources r", []string{"resources_search", "resources_trgm", "resources_tsv"}},
	} {
		m.do("GET", tc.path+"?q=%20%20%20", "", 200)
		const prepared = `SELECT name, cardinality(parameter_types) FROM pg_prepared_statements
 WHERE strpos(statement, $1)>0 AND strpos(statement,'core.search_tokens(')>0`
		from := "FROM core." + tc.table + " "
		var name string
		var n int
		if err := pool.QueryRow(ctx, prepared, from).Scan(&name, &n); err != pgx.ErrNoRows {
			t.Fatalf("%s: whitespace prepared search %q: %v", tc.table, name, err)
		}
		m.do("GET", tc.path+"?q=Stargazng", "", 200)
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			// EXPLAIN EXECUTE must plan without specializing on the argument values.
			if _, err := tx.Exec(ctx, "SET LOCAL plan_cache_mode = force_generic_plan"); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, prepared, from).Scan(&name, &n); err != nil {
				return err
			}
			// The real request above binds the term. The generic plan must be
			// independent of both its value and its position in sqlc parameters.
			query := fmt.Sprintf("EXPLAIN (FORMAT JSON, COSTS OFF) EXECUTE %s(%sNULL)",
				pgx.Identifier{name}.Sanitize(), strings.Repeat("NULL,", n-1))
			var plan string
			if err := tx.QueryRow(ctx, query).Scan(&plan); err != nil {
				return err
			}
			for _, index := range tc.indexes {
				if !strings.Contains(plan, `"`+index+`"`) {
					return fmt.Errorf("missing %s in %s", index, plan)
				}
			}
			t.Log(tc.table, tc.indexes)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func checkHybridSearch(t *testing.T, m client, path, code string) {
	t.Helper()
	type result struct {
		Items []struct {
			Code string `json:"short_code"`
		} `json:"items"`
		Next string `json:"next_cursor"`
	}
	for _, q := range []string{"观星 望远镜", "高数 习题", "观星 ", " 观星\t 望远镜 "} {
		page := decode[result](t, m.do("GET", path+"?q="+url.QueryEscape(q), "", 200))
		if len(page.Items) != 1 || page.Items[0].Code != code {
			t.Errorf("%s q=%q: got %v, want only %s", path, q, page.Items, code)
		}
	}
	first := decode[result](t, m.do("GET", path+"?limit=1", "", 200))
	if first.Next == "" {
		t.Fatal("expected another page", path)
	}
	for _, q := range []string{"%20", "%20%20%20"} {
		page := decode[result](t, m.do("GET", path+"?q="+q+"&limit=1", "", 200))
		if !slices.Equal(page.Items, first.Items) || page.Next != first.Next {
			t.Errorf("%s q=%s: whitespace changed the first page or cursor", path, q)
		}
	}
}
