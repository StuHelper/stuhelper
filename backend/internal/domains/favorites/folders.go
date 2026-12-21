package favorites

import (
	"context"
	"fmt"
	"strings"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type Extension struct{}

func (*Extension) Capability() string { return "favorites" }

const base = "/api/v1/favorites"

var read = app.RoutePolicy{Auth: app.Member, Cache: app.CachePrivateETag, Guard: app.None, Consent: app.Required}
var write = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}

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
	if _, err := tx.Exec(ctx, "INSERT INTO core.favorite_folders(owner_id,is_default) VALUES($1,true) ON CONFLICT DO NOTHING", o.uid); err != nil {
		return o, err
	}
	err := tx.QueryRow(ctx, "SELECT id::text FROM core.favorite_folders WHERE owner_id=$1 AND is_default", o.uid).Scan(&o.folder)
	return o, err
}
func run[T any](ctx context.Context, a *app.API, action, key string, request any, fn func(pgx.Tx, owner) (T, error)) (*out[T], error) {
	opts := app.UserReplay(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: "favorites." + action + ":" + app.Current(ctx).ID, Key: key, Request: request}, app.UserActiveOnly)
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
	var name string
	err := tx.QueryRow(ctx, "SELECT normalize($1::text)", strings.TrimSpace(in)).Scan(&name)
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
		readPage := func(q interface {
			Query(context.Context, string, ...any) (pgx.Rows, error)
		}) error {
			rows, err := q.Query(ctx, `SELECT to_jsonb(f)-'owner_id' FROM core.favorite_folders f WHERE owner_id=$1
 AND ($2='' OR (NOT is_default,sort_order,id)>($3::bool,$4::int,nullif($2,'')::uuid))
 ORDER BY is_default DESC,sort_order,id LIMIT $5`, uid, pos.ID, !pos.Default, pos.Order, i.Limit+1)
			if err != nil {
				return err
			}
			result.Items, err = pgx.CollectRows(rows, pgx.RowTo[FavoriteFolder])
			if err == nil && len(result.Items) > i.Limit {
				last := result.Items[i.Limit-1]
				result.Items = result.Items[:i.Limit]
				result.Next, err = codec.Encode(position{last.ID, last.Default, last.Order})
			}
			return err
		}
		err := readPage(a.Pool())
		if err == nil && len(result.Items) == 0 && i.Cursor == "" {
			err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
				if err := app.LockUserInTx(ctx, tx, uid, app.UserAllowClosing); err != nil {
					return err
				}
				var closing bool
				if err := tx.QueryRow(ctx, "SELECT status='closing' FROM identity.users WHERE id=$1", uid).Scan(&closing); err != nil || closing {
					return err
				}
				if _, err := prepare(ctx, tx); err != nil {
					return err
				}
				return readPage(tx)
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
			err = tx.QueryRow(ctx, `INSERT INTO core.favorite_folders AS f(owner_id,name,sort_order)
 SELECT $1,$2,$3 WHERE (SELECT count(*) FROM core.favorite_folders WHERE owner_id=$1)<200 RETURNING to_jsonb(f)-'owner_id'`, o.uid, name, i.Body.Order).Scan(&f)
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
			var name *string
			if i.Body.Name != nil {
				n, err := folderName(ctx, tx, *i.Body.Name)
				if err != nil {
					return f, err
				}
				name = &n
			}
			err := tx.QueryRow(ctx, `UPDATE core.favorite_folders f SET name=coalesce($3,name),sort_order=coalesce($4,sort_order),revision=revision+1,updated_at=now()
 WHERE owner_id=$1 AND id=$2 AND NOT is_default AND revision=$5 RETURNING to_jsonb(f)-'owner_id'`, o.uid, i.ID, name, i.Body.Order, i.Body.Expected).Scan(&f)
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
			var revision int32
			if err := tx.QueryRow(ctx, "SELECT revision FROM core.favorite_folders WHERE owner_id=$1 AND id=$2 FOR UPDATE", o.uid, i.ID).Scan(&revision); err != nil {
				return FavoriteChange{}, err
			}
			if i.Body != nil && revision != i.Body.Expected {
				return FavoriteChange{}, app.Conflict()
			}
			tag, err := tx.Exec(ctx, `WITH locked AS MATERIALIZED (
 SELECT id FROM core.favorite_items WHERE owner_id=$1 AND folder_id=$2 ORDER BY id FOR UPDATE
) UPDATE core.favorite_items f SET folder_id=$3,revision=f.revision+1,updated_at=now() FROM locked l WHERE f.id=l.id`, o.uid, i.ID, o.folder)
			if err != nil {
				return FavoriteChange{}, err
			}
			_, err = tx.Exec(ctx, "DELETE FROM core.favorite_folders WHERE owner_id=$1 AND id=$2 AND NOT is_default", o.uid, i.ID)
			return FavoriteChange{tag.RowsAffected()}, err
		})
	})
}
