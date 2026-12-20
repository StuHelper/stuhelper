package community

import (
	"context"
	"errors"
	"io"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
)

type Asset struct {
	AssetID string `path:"asset_id" format:"uuid"`
}

func (e *Extension) images(a *app.API) {
	const suffix = "/images/{asset_id}"
	app.Register(a, media.ImageOperation(postPath+suffix, "getCommunityImage"), write, func(ctx context.Context, i *struct {
		PostPath
		Asset
	}) (*media.StreamResponse, error) {
		return e.image(ctx, a, i.AssetID, i.Code, "", "")
	})
	for _, r := range []struct{ path, permission, id string }{
		{"/posts/", "moderation.decide", "previewCommunityImage"},
		{"/managed/", moderate, "previewManagedCommunityImage"},
	} {
		app.Register(a, media.ImageOperation(admin+r.path+"{id}"+suffix+"/preview", r.id), app.AdminPolicy(r.permission, app.ScopeResource), func(ctx context.Context, i *struct {
			app.ResourceID
			Asset
		}) (*media.StreamResponse, error) {
			return e.image(ctx, a, i.AssetID, "", i.ID, r.permission)
		})
	}
}
func (e *Extension) image(ctx context.Context, a *app.API, asset, code, id, permission string) (*media.StreamResponse, error) {
	var school, campus, key, typ string
	var size int64
	err := a.Pool().QueryRow(ctx, `SELECT s.slug,coalesce(c.slug,''),b.object_key,m.mime_type,b.size_bytes
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
 JOIN core.community_post_images i ON i.post_id=p.id JOIN core.media_assets m ON m.id=i.media_asset_id JOIN core.media_blobs b ON b.id=m.blob_id
 WHERE m.id=$1 AND m.module='community' AND m.target_id=p.id AND m.state='active' AND m.purpose='community_image' AND b.state='ready' AND b.storage_driver=$4
 AND (p.id=nullif($2,'')::uuid OR ($2='' AND p.short_code=$3 AND `+published+` AND (p.author_id=$5::uuid OR `+available+`)))`,
		asset, id, code, e.Storage.Kind(), app.Current(ctx).ID).Scan(&school, &campus, &key, &typ, &size)
	if err != nil {
		return nil, app.ResourceError(err)
	}
	if permission != "" && !app.CurrentSession(ctx).Allows(permission, scope(school, campus)) {
		return nil, app.Forbidden()
	}
	if !media.RasterImage(typ) || size > media.CommunityImageMax {
		return nil, app.NotFound()
	}
	f, err := e.Storage.Open(ctx, key)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, app.NotFound()
	}
	if err != nil {
		return nil, err
	}
	return media.Stream(asset, typ, true, 0, size, size, false, func(w io.Writer) error {
		defer func() { _ = f.Close() }()
		_, err := io.CopyN(w, f, size)
		return err
	}), nil
}
