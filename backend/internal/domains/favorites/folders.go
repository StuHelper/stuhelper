package favorites

import (
	"context"
	"fmt"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Extension struct{}

func (*Extension) Capability() string { return "favorites" }

const base = "/api/v1/favorites"

var read = app.RoutePolicy{Auth: app.Member, Cache: app.CachePrivateETag, Guard: app.None, Consent: app.Required}
var write = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}
var writeDeferred = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required, DeferredSchoolScope: true}

func op(m, path, id string) app.Operation {
	return app.Operation{Method: m, Path: base + path, OperationID: id}
}

type out[T any] struct{ Body T }

func reply[T any](v T, err error) (*out[T], error) { return &out[T]{v}, app.ResourceError(err) }

type Mutation struct {
	Key string `header:"Idempotency-Key" required:"true"`
}
type FavoriteFolder struct {
	ID       string `json:"id" format:"uuid"`
	Name     string `json:"name"`
	Default  bool   `json:"is_default"`
	Order    int32  `json:"sort_order"`
	Revision int32  `json:"revision"`
}
type FavoriteFolders struct {
	Next  string           `json:"next_cursor,omitempty"`
	Items []FavoriteFolder `json:"items" nullable:"false"`
}
type FavoriteFolderFields struct {
	Name  string `json:"name" minLength:"1" maxLength:"80" doc:"1 to 20 characters after trimming and NFC normalization."`
	Order int32  `json:"sort_order,omitempty"`
}
type FavoriteChange struct {
	Affected int64 `json:"affected"`
}
type owner struct{ uid, folder string }

// Serialize per-owner caps, first use and folder deletion with account closure.
func prepare(ctx context.Context, tx pgx.Tx) (owner, error) {
	o := owner{uid: app.Current(ctx).ID}
	if err := sqlc.New(tx).EnsureDefaultFolder(ctx, o.uid); err != nil {
		return o, err
	}
	var err error
	o.folder, err = sqlc.New(tx).DefaultFolderID(ctx, o.uid)
	return o, err
}
func run[T any](ctx context.Context, a *app.API, action, key string, request any, fn func(pgx.Tx, owner) (T, error)) (*out[T], error) {
	return runScoped(ctx, a, action, key, request, nil, fn)
}
func runScoped[T any](ctx context.Context, a *app.API, action, key string, request any, authorize func(pgx.Tx) error, fn func(pgx.Tx, owner) (T, error)) (*out[T], error) {
	uid := app.Current(ctx).ID
	opts := app.ReplayOptions{
		Pool:    a.Pool(),
		Scope:   "favorites." + action + ":" + uid,
		Key:     key,
		Request: request,
		Authorize: func(tx pgx.Tx) error {
			if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
				return err
			}
			if authorize != nil {
				return authorize(tx)
			}
			return nil
		},
	}
	return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (T, error) {
		o, err := prepare(ctx, tx)
		if err != nil {
			var zero T
			return zero, err
		}
		return fn(tx, o)
	}))
}
func folderName(ctx context.Context, tx pgx.Tx, in string) (string, error) {
	name, err := sqlc.New(tx).NormalizeFolderName(ctx, strings.TrimSpace(in))
	if err == nil && (name == "" || len([]rune(name)) > 20) {
		return "", app.Invalid()
	}
	return name, err
}
func (e *Extension) Register(a *app.API) {
	e.items(a)
	app.Register(a, op("GET", "/folders", "listFavoriteFolders"), read, func(ctx context.Context, i *struct {
		Cursor string `query:"cursor" maxLength:"4096"`
		Limit  int    `query:"limit" default:"100" minimum:"1" maximum:"100"`
	}) (*out[FavoriteFolders], error) {
		type position struct {
			ID      string
			Default bool
			Order   int32
		}
		codec := app.Codec[position]{Key: []byte(a.Config().CursorKey), MaxBytes: 128, Scope: fmt.Sprintf("favorite-folders:%s:%d", app.Current(ctx).ID, i.Limit)}
		var pos position
		if i.Cursor != "" {
			var err error
			if pos, err = codec.Decode(i.Cursor); err != nil {
				return nil, err
			}
		}
		var result FavoriteFolders
		uid := app.Current(ctx).ID
		readPage := func(q *sqlc.Queries) error {
			rows, err := q.ListFavoriteFolders(ctx, sqlc.ListFavoriteFoldersParams{
				Uid:        uid,
				LastID:     pos.ID,
				NonDefault: !pos.Default,
				LastOrder:  pos.Order,
				PageSize:   int32(i.Limit + 1),
			})
			result.Items, err = app.DecodeRows[FavoriteFolder](rows, err)
			if err == nil && len(result.Items) > i.Limit {
				last := result.Items[i.Limit-1]
				result.Items = result.Items[:i.Limit]
				result.Next, err = codec.Encode(position{last.ID, last.Default, last.Order})
			}
			return err
		}
		err := readPage(a.Queries())
		if err == nil && len(result.Items) == 0 && i.Cursor == "" {
			err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
				if err := app.LockUserInTx(ctx, tx, uid, app.UserAllowClosing); err != nil {
					return err
				}
				closing, err := sqlc.New(tx).FavoriteOwnerClosing(ctx, uid)
				if err != nil || closing {
					return err
				}
				if _, err := prepare(ctx, tx); err != nil {
					return err
				}
				return readPage(sqlc.New(tx))
			})
		}
		return reply(result, err)
	})
	app.Register(a, op("POST", "/folders", "createFavoriteFolder"), write, func(ctx context.Context, i *struct {
		Mutation
		Body FavoriteFolderFields
	}) (*out[FavoriteFolder], error) {
		return run(ctx, a, "create", i.Key, i, func(tx pgx.Tx, o owner) (FavoriteFolder, error) {
			var f FavoriteFolder
			name, err := folderName(ctx, tx, i.Body.Name)
			if err != nil {
				return f, err
			}
			f, err = app.DecodeRow[FavoriteFolder](sqlc.New(tx).CreateFavoriteFolder(ctx, sqlc.CreateFavoriteFolderParams{Uid: o.uid, Name: name, SortOrder: i.Body.Order}))
			if err == pgx.ErrNoRows {
				return f, app.Conflict()
			}
			return f, err
		})
	})
	app.Register(a, op("PATCH", "/folders/{id}", "editFavoriteFolder"), write, func(ctx context.Context, i *struct {
		Mutation
		app.ResourceID
		Body struct {
			app.ExpectedRevision
			Name  *string `json:"name,omitempty" minLength:"1" maxLength:"80" doc:"1 to 20 characters after trimming and NFC normalization."`
			Order *int32  `json:"sort_order,omitempty"`
		}
	}) (*out[FavoriteFolder], error) {
		return run(ctx, a, "edit", i.Key, i, func(tx pgx.Tx, o owner) (FavoriteFolder, error) {
			var f FavoriteFolder
			if strings.EqualFold(i.ID, o.folder) {
				return f, app.Forbidden()
			}
			var name pgtype.Text
			var order pgtype.Int4
			if i.Body.Order != nil {
				order = pgtype.Int4{Int32: *i.Body.Order, Valid: true}
			}
			if i.Body.Name != nil {
				n, err := folderName(ctx, tx, *i.Body.Name)
				if err != nil {
					return f, err
				}
				name = pgtype.Text{String: n, Valid: true}
			}
			f, err := app.DecodeRow[FavoriteFolder](sqlc.New(tx).UpdateFavoriteFolder(ctx, sqlc.UpdateFavoriteFolderParams{
				Name:      name,
				SortOrder: order,
				Uid:       o.uid,
				ID:        i.ID,
				Expected:  i.Body.Expected,
			}))
			if err == pgx.ErrNoRows {
				return f, app.Conflict()
			}
			return f, err
		})
	})
	app.Register(a, op("DELETE", "/folders/{id}", "deleteFavoriteFolder"), write, func(ctx context.Context, i *struct {
		Mutation
		app.ResourceID
		Body *app.ExpectedRevision
	}) (*out[FavoriteChange], error) {
		return run(ctx, a, "delete", i.Key, i, func(tx pgx.Tx, o owner) (FavoriteChange, error) {
			if strings.EqualFold(i.ID, o.folder) {
				return FavoriteChange{}, app.Forbidden()
			}
			revision, err := sqlc.New(tx).LockFavoriteFolder(ctx, sqlc.LockFavoriteFolderParams{Uid: o.uid, ID: i.ID})
			if err != nil {
				return FavoriteChange{}, err
			}
			if i.Body != nil && revision != i.Body.Expected {
				return FavoriteChange{}, app.Conflict()
			}
			affected, err := sqlc.New(tx).MoveFolderItems(ctx, sqlc.MoveFolderItemsParams{Destination: o.folder, Uid: o.uid, Folder: i.ID})
			if err != nil {
				return FavoriteChange{}, err
			}
			err = sqlc.New(tx).DeleteFavoriteFolder(ctx, sqlc.DeleteFavoriteFolderParams{Uid: o.uid, ID: i.ID})
			return FavoriteChange{affected}, err
		})
	})
}
