package favorites

import (
	"context"
	"encoding/json"
	"errors"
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
	var items []FavoriteItem
	if i.Sort == "name" {
		items, err = app.DecodeRows[FavoriteItem](a.Queries().ListFavoriteItemsName(ctx, sqlc.ListFavoriteItemsNameParams{
			Uid:       uid,
			Folder:    i.Folder,
			Kind:      i.Kind,
			Query:     i.Q,
			Ids:       ids,
			LastID:    pos.ID,
			LastTitle: pos.Title,
			PageSize:  int32(i.Limit + 1),
		}))
	} else {
		items, err = app.DecodeRows[FavoriteItem](a.Queries().ListFavoriteItemsNewest(ctx, sqlc.ListFavoriteItemsNewestParams{
			Uid:      uid,
			Folder:   i.Folder,
			Kind:     i.Kind,
			Query:    i.Q,
			Ids:      ids,
			LastID:   pos.ID,
			PageSize: int32(i.Limit + 1),
		}))
	}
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
func (t *FavoriteTarget) canonical(ctx context.Context, tx pgx.Tx) error {
	q := sqlc.New(tx)
	// Serialize bookmarks with catalog redirection, including a concurrent merge of the canonical entry.
	var lock, active func(context.Context, string) (string, error)
	switch t.Kind {
	case "course":
		lock, active = q.LockFavoriteCourse, q.LockActiveFavoriteCourse
	case "teacher":
		lock, active = q.LockFavoriteTeacher, q.LockActiveFavoriteTeacher
	default:
		return nil
	}
	id, err := lock(ctx, t.Target)
	if err != nil {
		return err
	}
	if !strings.EqualFold(t.Target, id) {
		id, err = active(ctx, id)
		if err != nil {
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
	uid := app.Current(ctx).ID
	var canonicalTarget FavoriteTarget
	check := func(tx pgx.Tx) error {
		canonicalTarget = i.Body.FavoriteTarget
		if err := canonicalTarget.canonical(ctx, tx); err != nil {
			return err
		}
		school, err := sqlc.New(tx).FavoriteTargetSchool(ctx, sqlc.FavoriteTargetSchoolParams{
			Uid:    uid,
			Kind:   canonicalTarget.Kind,
			Target: canonicalTarget.Target,
		})
		if err != nil {
			return err
		}
		if prob := a.CheckGuardScopeTx(ctx, tx, "setFavoriteTarget", school); prob != nil {
			return prob
		}
		return nil
	}
	return runScoped(ctx, a, "set", i.Key, i, check, func(tx pgx.Tx, o owner) (FavoriteItem, error) {
		var item FavoriteItem
		folder := i.Body.Folder
		if folder == "" {
			folder = o.folder
		}
		row, err := sqlc.New(tx).VisibleFavoriteTarget(ctx, sqlc.VisibleFavoriteTargetParams{Kind: canonicalTarget.Kind, Target: canonicalTarget.Target})
		item.Code, item.School, item.Title = row.ShortCode, row.Slug, row.Title
		if err != nil {
			return item, err
		}
		item, err = app.DecodeRow[FavoriteItem](sqlc.New(tx).SetFavoriteItem(ctx, sqlc.SetFavoriteItemParams{
			Uid:    o.uid,
			Folder: folder,
			Kind:   canonicalTarget.Kind,
			Target: canonicalTarget.Target,
			Code:   item.Code,
			School: item.School,
			Title:  item.Title,
		}))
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
		var affected int64
		var err error
		if folder == "" {
			affected, err = sqlc.New(tx).DeleteFavoriteItems(ctx, sqlc.DeleteFavoriteItemsParams{Uid: o.uid, Ids: ids})
		} else {
			affected, err = sqlc.New(tx).MoveFavoriteItems(ctx, sqlc.MoveFavoriteItemsParams{Folder: folder, Uid: o.uid, Ids: ids})
		}
		if err == nil && affected != int64(len(ids)) {
			return FavoriteChange{}, app.NotFound()
		}
		return FavoriteChange{affected}, err
	})
}

func (*Extension) items(a *app.API) {
	app.Register(a, op("GET", "/items", "listFavoriteItems"), read, func(ctx context.Context, i *itemList) (*out[FavoritePage], error) { return list(ctx, a, i) })
	app.Register(a, op("POST", "/targets/set", "setFavoriteTarget"), writeDeferred, func(ctx context.Context, i *setFavoriteInput) (*out[FavoriteItem], error) { return set(ctx, a, i) })
	app.Register(a, op("POST", "/targets/remove", "removeFavoriteTarget"), writeDeferred, func(ctx context.Context, i *struct {
		Mutation
		Body FavoriteTarget
	}) (*out[FavoriteChange], error) {
		uid := app.Current(ctx).ID
		var canonicalTarget FavoriteTarget
		check := func(tx pgx.Tx) error {
			canonicalTarget = i.Body
			if err := canonicalTarget.canonical(ctx, tx); err != nil {
				return err
			}
			school, err := sqlc.New(tx).FavoriteTargetSchool(ctx, sqlc.FavoriteTargetSchoolParams{
				Uid:    uid,
				Kind:   canonicalTarget.Kind,
				Target: canonicalTarget.Target,
			})
			if err != nil {
				return err
			}
			if prob := a.CheckGuardScopeTx(ctx, tx, "removeFavoriteTarget", school); prob != nil {
				return prob
			}
			return nil
		}
		return runScoped(ctx, a, "remove", i.Key, i, check, func(tx pgx.Tx, o owner) (FavoriteChange, error) {
			affected, err := sqlc.New(tx).RemoveFavoriteTarget(ctx, sqlc.RemoveFavoriteTargetParams{Uid: o.uid, Kind: canonicalTarget.Kind, Target: canonicalTarget.Target})
			return FavoriteChange{affected}, err
		})
	})
	app.Register(a, op("POST", "/items/{id}/refresh", "refreshFavoriteItem"), writeDeferred, func(ctx context.Context, i *struct {
		Mutation
		app.ResourceID
	}) (*out[FavoriteItem], error) {
		uid := app.Current(ctx).ID
		check := func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			liveSchool, err := q.FavoriteItemSchool(ctx, sqlc.FavoriteItemSchoolParams{Uid: uid, ID: i.ID})
			hasLive := true
			if errors.Is(err, pgx.ErrNoRows) {
				hasLive = false
				liveSchool = ""
			} else if err != nil {
				return err
			}
			digest, herr := app.ReplayRequestHash(i)
			if herr != nil {
				return herr
			}
			meta, rerr := q.FindFavoriteReplayAuthMeta(ctx, sqlc.FindFavoriteReplayAuthMetaParams{
				ExpectedID:     i.ID,
				Scope:          "favorites.refresh:" + uid,
				IdempotencyKey: i.Key,
				RequestHash:    digest,
			})
			if rerr != nil && !errors.Is(rerr, pgx.ErrNoRows) {
				return rerr
			}
			school := liveSchool
			if rerr == nil {
				if meta.HasConflictingSchool || !meta.EntityMatches || !app.ValidSchoolSlug(meta.SchoolSlug) {
					return app.Forbidden()
				}
				if hasLive && meta.SchoolSlug != liveSchool {
					return app.Forbidden()
				}
				school = meta.SchoolSlug
			}
			if prob := a.CheckGuardScopeTx(ctx, tx, "refreshFavoriteItem", school); prob != nil {
				return prob
			}
			return nil
		}
		return runScoped(ctx, a, "refresh", i.Key, i, check, func(tx pgx.Tx, o owner) (FavoriteItem, error) {
			return app.DecodeRow[FavoriteItem](sqlc.New(tx).RefreshFavoriteItem(ctx, sqlc.RefreshFavoriteItemParams{Uid: o.uid, ID: i.ID}))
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
	if p.Kind != "course" && p.Kind != "teacher" || p.Source == p.Target {
		return nil
	}
	// Lock both sides together before deleting duplicates and moving the rest.
	err := sqlc.New(tx).DeleteDuplicateFavorites(ctx, sqlc.DeleteDuplicateFavoritesParams{Source: p.Source, Target: p.Target, Kind: p.Kind})
	if err != nil {
		return err
	}
	if p.Kind == "teacher" {
		return sqlc.New(tx).MoveTeacherFavorites(ctx, sqlc.MoveTeacherFavoritesParams{Kind: p.Kind, Source: p.Source, Target: p.Target, Sid: p.Sid})
	}
	return sqlc.New(tx).MoveCourseFavorites(ctx, sqlc.MoveCourseFavoritesParams{Kind: p.Kind, Source: p.Source, Target: p.Target, Sid: p.Sid})
}
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	if err := sqlc.New(tx).DeleteUserFavorites(ctx, uid); err != nil {
		return err
	}
	return sqlc.New(tx).DeleteUserFolders(ctx, uid)
}
