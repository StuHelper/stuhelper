package community

import (
	"context"
	"errors"
	"io"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
)

type Asset struct {
	AssetID string `path:"asset_id" format:"uuid"`
}

func (e *Extension) images(a *app.API) {
	const suffix = "/images/{asset_id}"
	app.Register(a, attachment.ImageOperation(postPath+suffix, "getCommunityImage"), write, func(ctx context.Context, i *struct {
		PostPath
		Asset
	}) (*attachment.StreamResponse, error) {
		return e.image(ctx, a, i.AssetID, i.Code, "", "")
	})
	for _, r := range []struct{ path, permission, id string }{
		{"/posts/", "moderation.decide", "previewCommunityImage"},
		{"/managed/", moderate, "previewManagedCommunityImage"},
	} {
		app.Register(a, attachment.ImageOperation(admin+r.path+"{id}"+suffix+"/preview", r.id), app.AdminPolicy(r.permission, app.ScopeResource), func(ctx context.Context, i *struct {
			app.ResourceID
			Asset
		}) (*attachment.StreamResponse, error) {
			return e.image(ctx, a, i.AssetID, "", i.ID, r.permission)
		})
	}
}
func (e *Extension) image(ctx context.Context, a *app.API, asset, code, id, permission string) (*attachment.StreamResponse, error) {
	row, err := a.Queries().CommunityImage(ctx, sqlc.CommunityImageParams{Asset: asset, PostID: id, Code: code, Viewer: app.Current(ctx).ID})
	school, campus, key, typ := row.Slug, row.Campus, row.ObjectKey, row.MimeType
	size, driver := row.SizeBytes, row.StorageDriver
	if err != nil {
		return nil, app.ResourceError(err)
	}
	if permission != "" && !app.CurrentSession(ctx).Allows(permission, scope(school, campus)) {
		return nil, app.Forbidden()
	}
	if !attachment.RasterImage(typ) || size > attachment.CommunityImageMax {
		return nil, app.NotFound()
	}
	drv, ok := e.Storage.ForDriver(driver)
	if !ok {
		return nil, app.ResourceError(objectstore.MissingDriver(driver))
	}
	f, err := drv.Open(ctx, key)
	if errors.Is(err, objectstore.ErrNotFound) {
		return nil, app.NotFound()
	}
	if err != nil {
		return nil, err
	}
	return attachment.Stream(asset, typ, true, 0, size, size, false, func(w io.Writer) error {
		defer func() { _ = f.Close() }()
		_, err := io.CopyN(w, f, size)
		return err
	}), nil
}
