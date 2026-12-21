package community

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (*Extension) Search(ctx context.Context, q *sqlc.Queries, p sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error) {
	if p.Department != "" || p.Kind != "post" && p.Kind != "all" {
		return nil, nil
	}
	rows, err := q.SearchPosts(ctx, sqlc.SearchPostsParams{LastRank: p.LastRank, LastLabel: p.LastLabel, LastID: p.LastID, LastKind: p.LastKind, PageSize: p.PageSize, Query: p.Query, Kind: p.Kind, School: p.School, Campus: p.Campus, Department: p.Department, Words: p.Words})
	hits := make([]sqlc.SearchCatalogRow, len(rows))
	for i, r := range rows {
		hits[i] = sqlc.SearchCatalogRow(r)
	}
	return hits, err
}
func (*Extension) MoveCatalog(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	if p.Source == p.Target || p.Kind != "teacher" && p.Kind != "course" {
		return nil
	}
	table := "core.courses"
	if p.Kind == "teacher" {
		table = "core.teachers"
	}
	// Catalog redirection runs after these listeners. Only follow a matching original campus.
	_, err := tx.Exec(ctx, `WITH moved AS (
 UPDATE core.community_posts p SET linked_id=$2,revision=p.revision+1,updated_at=now(),
 campus_id=CASE WHEN p.campus_id IS NOT DISTINCT FROM src.campus_id THEN nullif($3,'')::uuid ELSE p.campus_id END
 FROM `+table+` src WHERE p.linked_kind=$4 AND p.linked_id=$1 AND p.school_id=$5 AND src.id=$1
 RETURNING p.id,p.revision,p.campus_id), comments AS (
 UPDATE core.community_comments c SET campus_id=m.campus_id,revision=c.revision+1,updated_at=now()
 FROM moved m WHERE c.post_id=m.id AND c.campus_id IS DISTINCT FROM m.campus_id RETURNING c.id,c.revision,c.campus_id)
 UPDATE platform.moderation_tasks t SET campus_id=x.campus_id,target_revision=x.revision,revision=t.revision+1,updated_at=now()
 FROM (SELECT * FROM moved UNION ALL SELECT * FROM comments) x WHERE t.target_id=x.id AND t.module='community' AND t.state='waiting'`, p.Source, p.Target, p.Campus, p.Kind, p.Sid)
	return err
}
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	// Include liked threads and parents of affected comments in the same
	// ordered lock set as LockTargets, before touching images or replies.
	if _, err := tx.Exec(ctx, `SELECT id FROM core.community_posts WHERE author_id=$1
 OR id IN (SELECT post_id FROM core.community_post_likes WHERE user_id=$1)
 OR id IN (SELECT post_id FROM core.community_comments WHERE author_id=$1 AND state<>'published')
 ORDER BY id FOR UPDATE`, uid); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `DELETE FROM core.community_post_images i USING core.community_posts p
 WHERE p.author_id=$1 AND i.post_id=p.id RETURNING i.post_id::text`, uid)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if err = media.Release(ctx, tx, uid, "community", ids...); err != nil {
		return err
	}
	for _, query := range []string{
		`WITH removed AS (DELETE FROM core.community_post_likes WHERE user_id=$1 RETURNING post_id)
 UPDATE core.community_posts SET like_count=like_count-1 FROM removed WHERE id=post_id`,
		`UPDATE core.community_posts SET state=CASE WHEN zone='mutual_aid' OR channel='market' OR state<>'published' THEN 'withdrawn' ELSE state END,
 mutual_aid=mutual_aid-'contact_hint',revision=revision+1,updated_at=now() WHERE author_id=$1`,
		`WITH comments AS (UPDATE core.community_comments SET state='withdrawn',revision=revision+1,updated_at=now()
 WHERE author_id=$1 AND state<>'published' RETURNING id,state,revision)
 UPDATE platform.moderation_tasks t SET state=CASE WHEN x.state='withdrawn' THEN 'failed' ELSE t.state END,
 target_revision=x.revision,revision=t.revision+1,updated_at=now()
 FROM (SELECT id,state,revision FROM core.community_posts WHERE author_id=$1 UNION ALL SELECT * FROM comments) x
 WHERE t.module='community' AND t.target_id=x.id AND t.state='waiting'`,
	} {
		if _, err := tx.Exec(ctx, query, uid); err != nil {
			return err
		}
	}
	return nil
}
func (*Extension) Seed(ctx context.Context, p *pgxpool.Pool) error {
	_, err := p.Exec(ctx, `WITH posts AS (
 INSERT INTO core.community_posts(short_code,school_id,author_id,zone,channel,anonymous,state,title,body,mutual_aid,published_at,comment_count)
 SELECT v.code,s.id,u.id,v.zone,v.channel,v.anon,'published',v.title,v.body,v.aid,now(),1 FROM core.schools s CROSS JOIN identity.users u CROSS JOIN (VALUES
 ('8111111111','square','campus',false,'Reading club','Meet on Friday',NULL::jsonb),
 ('8222222222','mutual_aid','errand',false,'Library pickup','Collect a reserved book','{"status":"open"}'::jsonb),
 ('8333333333','square','team',true,'Chess partners','Looking for a practice partner',NULL::jsonb)
 ) v(code,zone,channel,anon,title,body,aid) WHERE s.slug='east' AND u.username='admin' ON CONFLICT DO NOTHING RETURNING *)
 INSERT INTO core.community_comments(post_id,school_id,author_id,anonymous,state,body,published_at)
 SELECT id,school_id,author_id,anonymous,'published','More details coming soon',now() FROM posts`)
	return err
}
