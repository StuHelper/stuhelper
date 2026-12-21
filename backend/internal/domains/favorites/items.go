package favorites

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type FavoriteTarget struct {
	Kind   string `json:"target_kind" enum:"course,teacher,resource,post,review"`
	Target string `json:"target_id" format:"uuid"`
}
type FavoriteItem struct {
	FavoriteTarget
	ID        string `json:"id" format:"uuid"`
	Folder    string `json:"folder_id" format:"uuid"`
	Code      string `json:"target_code"`
	School    string `json:"school_slug"`
	Title     string `json:"title_snapshot"`
	Available bool   `json:"available"`
	Revision  int32  `json:"revision"`
}
type FavoritePage struct {
	Items []FavoriteItem `json:"items" nullable:"false"`
	Next  string         `json:"next_cursor,omitempty"`
}
type itemList struct {
	Folder  string `query:"folder_id" format:"uuid"`
	Kind    string `query:"kind" enum:"course,teacher,resource,post,review"`
	Q       string `query:"q" maxLength:"150"`
	Sort    string `query:"sort" enum:"newest,name" default:"newest"`
	Targets string `query:"target_ids" maxLength:"3699" doc:"Up to 100 UUIDs of one kind. Set limit=100 for a single batch."`
	Cursor  string `query:"cursor" maxLength:"4096"`
	Limit   int    `query:"limit" default:"30" minimum:"1" maximum:"100"`
}
type position struct{ Title, ID string }

var uuid = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// One live member projection shared by add, refresh and the bounded page join.
// A missing row carries no title. Only the user's previous snapshot may be shown.
const live = `LATERAL (
 SELECT x.id,x.short_code,x.title,s.slug FROM (
 SELECT c.id,c.short_code,c.name AS title,c.school_id FROM core.courses c
 WHERE f.target_kind='course' AND c.id=f.target_id AND c.status='active'
 UNION ALL SELECT t.id,t.short_code,t.name,t.school_id FROM core.teachers t
 WHERE f.target_kind='teacher' AND t.id=f.target_id AND t.status='active'
 UNION ALL SELECT r.id,r.short_code,r.title,r.school_id FROM core.resources r JOIN core.courses c ON c.id=r.course_id
 WHERE f.target_kind='resource' AND r.id=f.target_id AND r.state='published' AND r.active_version_id IS NOT NULL AND c.status='active'
 UNION ALL SELECT p.id,p.short_code,p.title,p.school_id FROM core.community_posts p
 WHERE f.target_kind='post' AND p.id=f.target_id AND p.state='published' AND core.community_link_available(p.school_id,p.linked_kind,p.linked_id)
 UNION ALL SELECT r.id,r.short_code,coalesce(nullif(r.title,''),left(r.body,120)),r.school_id FROM core.reviews r
 WHERE f.target_kind='review' AND r.id=f.target_id AND r.state='published'
 AND (r.root_id IS NULL OR EXISTS(SELECT FROM core.reviews root WHERE root.id=r.root_id AND root.state='published'))
 ) x JOIN core.schools s ON s.id=x.school_id AND s.status='active'
) v`

func list(ctx context.Context, a *app.API, i *itemList) (*out[FavoritePage], error) {
	var ids []string
	if i.Targets != "" {
		ids = strings.Split(i.Targets, ",")
		if i.Kind == "" || len(ids) > 100 {
			return nil, app.Invalid()
		}
		for _, id := range ids {
			if !uuid.MatchString(id) {
				return nil, app.Invalid()
			}
		}
	}
	uid := app.Current(ctx).ID
	sig, err := json.Marshal([]any{uid, i.Folder, i.Kind, i.Q, i.Sort, i.Targets, i.Limit})
	if err != nil {
		return nil, err
	}
	codec := app.Codec[position]{Key: []byte(a.Config().CursorKey), Scope: "favorites:" + string(sig), MaxBytes: 2900}
	var pos position
	if i.Cursor != "" {
		pos, err = codec.Decode(i.Cursor)
		if err != nil {
			return nil, err
		}
	}
	order := "f.id DESC"
	if i.Sort == "name" {
		order = `f.title_snapshot COLLATE "C",f.id`
	}
	rows, err := a.Pool().Query(ctx, `WITH page AS MATERIALIZED (
 SELECT * FROM core.favorite_items f WHERE owner_id=$1 AND ($2='' OR folder_id=nullif($2,'')::uuid)
 AND ($3='' OR target_kind=$3) AND ($4='' OR strpos(lower(title_snapshot),lower($4))>0)
 AND ($5::uuid[] IS NULL OR target_id=ANY($5)) AND ($6='' OR CASE WHEN $7='name'
 THEN (title_snapshot COLLATE "C",id)>($8::text,nullif($6,'')::uuid) ELSE id<nullif($6,'')::uuid END)
 ORDER BY `+order+` LIMIT $9)
 SELECT to_jsonb(f)-'owner_id'||jsonb_build_object('available',v.id IS NOT NULL)
 FROM page f LEFT JOIN `+live+` ON true ORDER BY `+order, uid, i.Folder, i.Kind, i.Q, ids, pos.ID, i.Sort, pos.Title, i.Limit+1)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[FavoriteItem])
	if err != nil {
		return nil, err
	}
	page := FavoritePage{Items: items}
	if len(items) > i.Limit {
		page.Items = items[:i.Limit]
		last := items[i.Limit-1]
		page.Next, err = codec.Encode(position{last.Title, last.ID})
	}
	return reply(page, err)
}
func catalogTable(kind string) string {
	switch kind {
	case "course":
		return "core.courses"
	case "teacher":
		return "core.teachers"
	}
	return ""
}
func (t *FavoriteTarget) canonical(ctx context.Context, tx pgx.Tx) error {
	table := catalogTable(t.Kind)
	if table == "" {
		return nil
	}
	// Serialize bookmarks with catalog redirection, including a concurrent merge of the canonical entry.
	var id string
	if err := tx.QueryRow(ctx, "SELECT coalesce(canonical_id,id)::text FROM "+table+" WHERE id=$1 FOR SHARE", t.Target).Scan(&id); err != nil {
		return err
	}
	if !strings.EqualFold(t.Target, id) {
		if err := tx.QueryRow(ctx, "SELECT id::text FROM "+table+" WHERE id=$1 AND status='active' FOR SHARE", id).Scan(&id); err != nil {
			return err
		}
	}
	t.Target = id
	return nil
}

type setFavoriteInput struct {
	Mutation
	Body struct {
		FavoriteTarget
		Folder string `json:"folder_id,omitempty" format:"uuid"`
	}
}

func set(ctx context.Context, a *app.API, i *setFavoriteInput) (*out[FavoriteItem], error) {
	return run(ctx, a, "set", i.Key, i, func(tx pgx.Tx, o owner) (FavoriteItem, error) {
		var item FavoriteItem
		b := i.Body
		if err := b.canonical(ctx, tx); err != nil {
			return item, err
		}
		if b.Folder == "" {
			b.Folder = o.folder
		}
		err := tx.QueryRow(ctx, `WITH input AS (SELECT $1::text target_kind,$2::uuid target_id)
 SELECT v.short_code,v.slug,v.title FROM input f CROSS JOIN `+live, b.Kind, b.Target).Scan(&item.Code, &item.School, &item.Title)
		if err != nil {
			return item, err
		}
		err = tx.QueryRow(ctx, `INSERT INTO core.favorite_items AS f(owner_id,folder_id,target_kind,target_id,target_code,school_slug,title_snapshot)
 SELECT $1,$2,$3,$4,$5,$6,$7 WHERE (SELECT count(*) FROM core.favorite_items WHERE owner_id=$1)<10000
 OR EXISTS(SELECT FROM core.favorite_items WHERE owner_id=$1 AND target_kind=$3 AND target_id=$4)
 ON CONFLICT(owner_id,target_kind,target_id) DO UPDATE SET folder_id=excluded.folder_id,target_code=excluded.target_code,
 school_slug=excluded.school_slug,title_snapshot=excluded.title_snapshot,revision=f.revision+1,updated_at=now()
 RETURNING to_jsonb(f)-'owner_id'`, o.uid, b.Folder, b.Kind, b.Target, item.Code, item.School, item.Title).Scan(&item)
		if err == pgx.ErrNoRows {
			return item, app.Conflict()
		}
		item.Available = true
		return item, err
	})
}

type FavoriteSelection struct {
	IDs []string `json:"item_ids" minItems:"1" maxItems:"100" uniqueItems:"true" nullable:"false"`
}
type FavoriteMove struct {
	FavoriteSelection
	Folder string `json:"folder_id" format:"uuid"`
}

func batch(ctx context.Context, a *app.API, key string, ids []string, folder string) (*out[FavoriteChange], error) {
	return run(ctx, a, "batch", key, []any{ids, folder}, func(tx pgx.Tx, o owner) (FavoriteChange, error) {
		for _, id := range ids {
			if !uuid.MatchString(id) {
				return FavoriteChange{}, app.Invalid()
			}
		}
		args := []any{o.uid, ids}
		query := "DELETE FROM core.favorite_items"
		if folder != "" {
			query = "UPDATE core.favorite_items SET folder_id=$3,revision=revision+1,updated_at=now()"
			args = append(args, folder)
		}
		tag, err := tx.Exec(ctx, `WITH locked AS MATERIALIZED (
 SELECT id FROM core.favorite_items WHERE owner_id=$1 AND id=ANY($2::uuid[]) ORDER BY id FOR UPDATE
) `+query+" WHERE id IN (SELECT id FROM locked)", args...)
		if err == nil && tag.RowsAffected() != int64(len(ids)) {
			return FavoriteChange{}, app.NotFound()
		}
		return FavoriteChange{tag.RowsAffected()}, err
	})
}

func (*Extension) items(a *app.API) {
	app.Register(a, op("GET", "/items", "listFavoriteItems"), read, func(ctx context.Context, i *itemList) (*out[FavoritePage], error) { return list(ctx, a, i) })
	app.Register(a, op("POST", "/targets/set", "setFavoriteTarget"), write, func(ctx context.Context, i *setFavoriteInput) (*out[FavoriteItem], error) { return set(ctx, a, i) })
	app.Register(a, op("POST", "/targets/remove", "removeFavoriteTarget"), write, func(ctx context.Context, i *struct {
		Mutation
		Body FavoriteTarget
	}) (*out[FavoriteChange], error) {
		return run(ctx, a, "remove", i.Key, i, func(tx pgx.Tx, o owner) (FavoriteChange, error) {
			b := i.Body
			if err := b.canonical(ctx, tx); err != nil {
				return FavoriteChange{}, err
			}
			tag, err := tx.Exec(ctx, "DELETE FROM core.favorite_items WHERE owner_id=$1 AND target_kind=$2 AND target_id=$3", o.uid, b.Kind, b.Target)
			return FavoriteChange{tag.RowsAffected()}, err
		})
	})
	app.Register(a, op("POST", "/items/{id}/refresh", "refreshFavoriteItem"), write, func(ctx context.Context, i *struct {
		Mutation
		app.ResourceID
	}) (*out[FavoriteItem], error) {
		return run(ctx, a, "refresh", i.Key, i, func(tx pgx.Tx, o owner) (FavoriteItem, error) {
			var item FavoriteItem
			err := tx.QueryRow(ctx, `WITH current AS (
 SELECT f.*,v.short_code,v.title,v.slug FROM core.favorite_items f LEFT JOIN `+live+` ON true
 WHERE f.owner_id=$1 AND f.id=$2 FOR UPDATE OF f),
 refreshed AS (UPDATE core.favorite_items f SET target_code=c.short_code,title_snapshot=c.title,school_slug=c.slug,revision=f.revision+1,updated_at=now()
 FROM current c WHERE f.id=c.id AND c.short_code IS NOT NULL RETURNING f.*)
 SELECT to_jsonb(r)-'owner_id'||'{"available":true}'::jsonb FROM refreshed r
 UNION ALL SELECT to_jsonb(c)-'owner_id'||'{"available":false}'::jsonb FROM current c WHERE c.short_code IS NULL`, o.uid, i.ID).Scan(&item)
			return item, err
		})
	})
	app.Register(a, op("POST", "/items/batch-move", "batchMoveFavoriteItems"), write, func(ctx context.Context, i *struct {
		Mutation
		Body FavoriteMove
	}) (*out[FavoriteChange], error) {
		if i.Body.Folder == "" {
			return nil, app.Invalid()
		}
		return batch(ctx, a, i.Key, i.Body.IDs, i.Body.Folder)
	})
	app.Register(a, op("POST", "/items/batch-remove", "batchRemoveFavoriteItems"), write, func(ctx context.Context, i *struct {
		Mutation
		Body FavoriteSelection
	}) (*out[FavoriteChange], error) {
		return batch(ctx, a, i.Key, i.Body.IDs, "")
	})
}

func (*Extension) MoveCatalog(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	table := catalogTable(p.Kind)
	if table == "" || p.Source == p.Target {
		return nil
	}
	// Lock both sides together before deleting duplicates and moving the rest.
	_, err := tx.Exec(ctx, `WITH locked AS MATERIALIZED (
 SELECT id,owner_id,target_id FROM core.favorite_items
 WHERE target_kind=$1 AND target_id IN ($2,$3) ORDER BY id FOR UPDATE
)
 DELETE FROM core.favorite_items f USING locked src JOIN locked dst ON dst.owner_id=src.owner_id
 WHERE f.id=src.id AND src.target_id=$2 AND dst.target_id=$3`, p.Kind, p.Source, p.Target)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE core.favorite_items f SET target_id=t.id,target_code=t.short_code,revision=f.revision+1,updated_at=now() FROM "+table+" t WHERE f.target_kind=$1 AND f.target_id=$2 AND t.id=$3 AND t.school_id=$4", p.Kind, p.Source, p.Target, p.Sid)
	return err
}
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	if _, err := tx.Exec(ctx, `WITH locked AS MATERIALIZED (
 SELECT id FROM core.favorite_items WHERE owner_id=$1 ORDER BY id FOR UPDATE
) DELETE FROM core.favorite_items f USING locked l WHERE f.id=l.id`, uid); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM core.favorite_folders WHERE owner_id=$1", uid)
	return err
}
