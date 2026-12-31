package favorites

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type FavoriteTarget struct {
	Kind   string `json:"target_kind" enum:"course,teacher,resource,post,review,wiki"`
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
	Kind    string `query:"kind" enum:"course,teacher,resource,post,review,wiki"`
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
	// A subsequent merge may redirect both this alias and its destination.
	// Lock only the school first, then resolve the alias again under that lock.
	if _, err := q.LockFavoriteSchool(ctx, sqlc.LockFavoriteSchoolParams{Kind: t.Kind, Target: t.Target}); err != nil {
		return err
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

// Never replay a previously visible Wiki title after moderation or a rename.
func checkWikiReplay(ctx context.Context, tx pgx.Tx, cached FavoriteItem) error {
	if cached.Kind != "wiki" || !cached.Available {
		return nil
	}
	v, err := sqlc.New(tx).VisibleFavoriteTarget(ctx, sqlc.VisibleFavoriteTargetParams{Kind: cached.Kind, Target: cached.Target})
	if err != nil {
		return app.ResourceError(err)
	}
	if v.Title != cached.Title {
		return app.Conflict()
	}
	return nil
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
		if prob := a.CheckGuardScope(ctx, "setFavoriteTarget", school); prob != nil {
			return prob
		}
		if prob := a.CheckEligibility(ctx, app.EligibilityInput{
			Action:    "bookmark",
			School:    school,
			Principal: app.Current(ctx),
			Operation: "setFavoriteTarget",
		}); prob != nil {
			return prob
		}
		return nil
	}
	checkReplay := func(tx pgx.Tx, body []byte) error {
		var cached FavoriteItem
		if err := json.Unmarshal(body, &cached); err != nil {
			return err
		}
		return checkWikiReplay(ctx, tx, cached)
	}
	return runScoped(ctx, a, "set", i.Key, i, check, checkReplay, func(tx pgx.Tx, o owner) (FavoriteItem, error) {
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

type ExportedFavoriteFolder struct {
	ID        string    `json:"id" format:"uuid"`
	Name      string    `json:"name"`
	IsDefault bool      `json:"is_default"`
	SortOrder int32     `json:"sort_order"`
	Revision  int32     `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ExportedFavoriteItem struct {
	ID            string    `json:"id" format:"uuid"`
	FolderID      string    `json:"folder_id" format:"uuid"`
	TargetKind    string    `json:"target_kind"`
	TargetID      string    `json:"target_id" format:"uuid"`
	TargetCode    string    `json:"target_code"`
	SchoolSlug    string    `json:"school_slug"`
	TitleSnapshot string    `json:"title_snapshot"`
	Available     bool      `json:"available"`
	CurrentTitle  string    `json:"current_title"`
	CurrentCode   string    `json:"current_code"`
	RoutePath     string    `json:"route_path,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type FavoriteExport struct {
	DeliveryPurpose app.DeliveryPurpose      `json:"delivery_purpose"`
	ExportedAt      time.Time                `json:"exported_at"`
	Folders         []ExportedFavoriteFolder `json:"folders" nullable:"false"`
	Items           []ExportedFavoriteItem   `json:"items" nullable:"false"`
	NextAfterID     string                   `json:"next_after_id,omitempty"`
}

func resolveFavoriteRoute(kind, school, code string) string {
	if code == "" {
		return ""
	}
	switch kind {
	case "course":
		return "/courses/" + code
	case "teacher":
		return "/teachers/" + code
	case "resource":
		return "/resources/" + code
	case "post":
		return "/community/posts/" + code
	case "wiki":
		return "/schools/" + school + "/wiki/p/" + code
	case "review":
		return "/reviews/" + code
	default:
		return ""
	}
}

func (*Extension) items(a *app.API) {
	app.Register(a, op("GET", "/items", "listFavoriteItems"), read, func(ctx context.Context, i *itemList) (*out[FavoritePage], error) { return list(ctx, a, i) })
	app.Register(a, op("GET", "/export", "exportFavorites"), write, func(ctx context.Context, in *struct {
		AfterID string `query:"after_id" format:"uuid"`
		Limit   int32  `query:"limit" default:"50" minimum:"1" maximum:"100"`
	}) (*out[FavoriteExport], error) {
		uid := app.Current(ctx).ID
		exp := FavoriteExport{DeliveryPurpose: app.DeliveryExplicitExport}
		exp.ExportedAt = time.Now().UTC()
		exp.Folders = []ExportedFavoriteFolder{}
		exp.Items = []ExportedFavoriteItem{}
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			if in.AfterID == "" {
				fRows, err := q.ExportFavoriteFolders(ctx, uid)
				if err != nil {
					return err
				}
				for _, f := range fRows {
					exp.Folders = append(exp.Folders, ExportedFavoriteFolder{
						ID: f.ID, Name: f.Name, IsDefault: f.IsDefault, SortOrder: f.SortOrder,
						Revision: f.Revision, CreatedAt: f.CreatedAt.Time, UpdatedAt: f.UpdatedAt.Time,
					})
				}
			}
			iRows, err := q.ExportFavoriteItems(ctx, sqlc.ExportFavoriteItemsParams{
				Uid:      uid,
				AfterID:  in.AfterID,
				PageSize: in.Limit + 1,
			})
			if err != nil {
				return err
			}
			if len(iRows) > int(in.Limit) {
				iRows = iRows[:in.Limit]
				exp.NextAfterID = iRows[in.Limit-1].ID
			}
			for _, it := range iRows {
				route := ""
				if it.Available {
					route = resolveFavoriteRoute(it.TargetKind, it.SchoolSlug, it.CurrentCode)
				}
				exp.Items = append(exp.Items, ExportedFavoriteItem{
					ID: it.ID, FolderID: it.FolderID, TargetKind: it.TargetKind, TargetID: it.TargetID,
					TargetCode: it.TargetCode, SchoolSlug: it.SchoolSlug, TitleSnapshot: it.TitleSnapshot,
					Available: it.Available, CurrentTitle: it.CurrentTitle, CurrentCode: it.CurrentCode,
					RoutePath: route, CreatedAt: it.CreatedAt.Time, UpdatedAt: it.UpdatedAt.Time,
				})
			}
			return nil
		})
		return reply(exp, err)
	})
	app.Register(a, op("POST", "/targets/set", "setFavoriteTarget"), write, func(ctx context.Context, i *setFavoriteInput) (*out[FavoriteItem], error) { return set(ctx, a, i) })
	app.Register(a, op("POST", "/targets/remove", "removeFavoriteTarget"), write, func(ctx context.Context, i *struct {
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
			if prob := a.CheckGuardScope(ctx, "removeFavoriteTarget", school); prob != nil {
				return prob
			}
			return nil
		}
		return runScoped(ctx, a, "remove", i.Key, i, check, nil, func(tx pgx.Tx, o owner) (FavoriteChange, error) {
			affected, err := sqlc.New(tx).RemoveFavoriteTarget(ctx, sqlc.RemoveFavoriteTargetParams{Uid: o.uid, Kind: canonicalTarget.Kind, Target: canonicalTarget.Target})
			return FavoriteChange{affected}, err
		})
	})
	app.Register(a, op("POST", "/items/{id}/refresh", "refreshFavoriteItem"), write, func(ctx context.Context, i *struct {
		Mutation
		app.ResourceID
	}) (*out[FavoriteItem], error) {
		uid := app.Current(ctx).ID
		check := func(tx pgx.Tx) error {
			school, err := sqlc.New(tx).FavoriteItemSchool(ctx, sqlc.FavoriteItemSchoolParams{Uid: uid, ID: i.ID})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			if prob := a.CheckGuardScope(ctx, "refreshFavoriteItem", school); prob != nil {
				return prob
			}
			return nil
		}
		checkReplay := func(tx pgx.Tx, body []byte) error {
			var cached FavoriteItem
			if err := json.Unmarshal(body, &cached); err != nil {
				return err
			}
			if prob := a.CheckGuardScope(ctx, "refreshFavoriteItem", cached.School); prob != nil {
				return prob
			}
			return checkWikiReplay(ctx, tx, cached)
		}
		return runScoped(ctx, a, "refresh", i.Key, i, check, checkReplay, func(tx pgx.Tx, o owner) (FavoriteItem, error) {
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
