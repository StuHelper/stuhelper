package resources

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/jackc/pgx/v5"
)

type FileInput struct {
	ID    string `path:"file_id" format:"uuid"`
	Range string `header:"Range"`
}
type memberFile struct {
	FileInput
	Detail
}
type AdminFile struct {
	FileInput
	Version string `path:"version_id" format:"uuid"`
}
type packageInput struct {
	Key string `header:"Idempotency-Key" required:"true"`
	SchoolPath
	Body struct {
		IDs []string `json:"file_ids" minItems:"1" maxItems:"50" uniqueItems:"true"`
	}
}
type packageResult struct {
	ID   string `json:"id"`
	Path string `json:"download_path"`
}
type packageDownload struct {
	SchoolPath
	app.ResourceID
}

// Both package endpoints may stat up to 50 remote objects before sending headers.
func extendPackageDeadline(ctx huma.Context) []error {
	_, w := humachi.Unwrap(ctx)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	return nil
}
func (*packageInput) Resolve(ctx huma.Context) []error    { return extendPackageDeadline(ctx) }
func (*packageDownload) Resolve(ctx huma.Context) []error { return extendPackageDeadline(ctx) }

type object struct {
	key, name, mime string
	driver          objectstore.Driver
	size            int64
}
type lookup struct{ id, code, school, version, resource string }

type transferQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

const fileTables = `
 FROM core.resource_files f JOIN core.resource_versions v ON v.id=f.version_id JOIN core.resources r ON r.id=v.resource_id
 JOIN core.schools s ON s.id=r.school_id LEFT JOIN core.campuses p ON p.id=r.campus_id
 JOIN core.media_assets m ON m.id=f.media_asset_id JOIN core.media_blobs b ON b.id=m.blob_id`
const availableFile = `m.state='active' AND m.target_id=r.id AND b.state='ready'`
const fileSource = fileTables + ` WHERE f.id=$1::uuid AND ` + availableFile
const publicFile = `EXISTS(SELECT FROM core.visible_resources vr WHERE vr.id=r.id AND vr.active_version_id=v.id) AND v.state='published'`

// A version may be withdrawn while earlier ZIP entries are being sent.
// Check the current grant against the exact immutable object from preflight.
func checkPackageFile(ctx context.Context, q transferQuery, id, school string, o object) error {
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 `+fileSource+` AND `+publicFile+` AND s.slug=$2 AND b.object_key=$3 AND b.storage_driver=$4)`, id, school, o.key, o.driver.Kind()).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return app.NotFound()
	}
	return nil
}

func (e *Extension) resolve(ctx context.Context, q transferQuery, i lookup) (object, error) {
	var o object
	var s, c, driver string
	err := q.QueryRow(ctx, `SELECT b.object_key,f.display_name,m.mime_type,b.size_bytes,s.slug,coalesce(p.slug,''),b.storage_driver`+fileSource+`
 AND (($2='' AND (`+publicFile+`) AND ($3='' OR r.short_code=$3) AND ($4='' OR s.slug=$4))
 OR ($2<>'' AND v.id=nullif($2,'')::uuid AND v.state<>'draft'
 AND ($5='' OR (r.id=nullif($5,'')::uuid AND r.state<>'draft'))))`, i.id, i.version, i.code, i.school, i.resource).Scan(&o.key, &o.name, &o.mime, &o.size, &s, &c, &driver)
	if err != nil {
		return o, app.ResourceError(err)
	}
	if i.version != "" {
		permission := "moderation.decide"
		if i.resource != "" {
			permission = moderate
		}
		if !app.CurrentSession(ctx).Allows(permission, scope(s, c)) {
			return o, app.Forbidden()
		}
	}
	if !attachment.ValidName(o.name) {
		return o, app.NotFound()
	}
	var ok bool
	o.driver, ok = e.Storage.ForDriver(driver)
	if !ok {
		return o, app.ResourceError(objectstore.MissingDriver(driver))
	}
	n, err := o.driver.Stat(ctx, o.key)
	if errors.Is(err, objectstore.ErrNotFound) {
		return o, app.NotFound()
	}
	if err != nil {
		return o, err
	}
	if n != o.size {
		return o, objectstore.ErrStorage
	}
	return o, nil
}
func parseRange(s string, n int64) (int64, int64, error) {
	if s == "" {
		return 0, n, nil
	}
	left, right, ok := strings.Cut(strings.TrimPrefix(s, "bytes="), "-")
	num := func(s string) (int64, bool) { v, err := strconv.ParseUint(s, 10, 63); return int64(v), err == nil }
	if ok && n > 0 && strings.HasPrefix(s, "bytes=") {
		if left == "" {
			if v, ok := num(right); ok && v > 0 {
				return n - min(n, v), min(n, v), nil
			}
		}
		if start, ok := num(left); ok && start < n {
			if right == "" {
				return start, n - start, nil
			}
			if end, ok := num(right); ok && end >= start {
				return start, min(end, n-1) - start + 1, nil
			}
		}
	}
	return 0, 0, huma.ErrorWithHeaders(app.NewError(416, "range_not_satisfiable", "Invalid byte range"), http.Header{"Content-Range": {fmt.Sprintf("bytes */%d", n)}, "Accept-Ranges": {"bytes"}})
}

func (e *Extension) serve(ctx context.Context, a *app.API, i lookup, span string, inline bool) (*huma.StreamResponse, error) {
	o, err := e.resolve(ctx, a.Pool(), i)
	if err != nil {
		return nil, err
	}
	if inline && !attachment.Safe(o.mime) {
		return nil, app.NewError(415, "unsupported_media_type", "Preview unavailable")
	}
	start, n, err := parseRange(span, o.size)
	if err != nil {
		return nil, err
	}
	var f io.ReadCloser
	if span != "" {
		f, err = o.driver.OpenRange(ctx, o.key, start, n)
	} else {
		f, err = o.driver.Open(ctx, o.key)
	}
	if errors.Is(err, objectstore.ErrNotFound) {
		return nil, app.NotFound()
	}
	if err != nil {
		return nil, err
	}
	return attachment.Stream(o.name, o.mime, inline, start, n, o.size, span != "", func(w io.Writer) error { defer func() { _ = f.Close() }(); _, err := io.CopyN(w, f, n); return err }), nil
}
func streamOp(path, id string) huma.Operation {
	content := map[string]*huma.MediaType{"application/octet-stream": {Schema: &huma.Schema{Type: "string", Format: "binary"}}}
	if id == "downloadResourcePackage" {
		content["application/zip"] = content["application/octet-stream"]
	}
	return huma.Operation{Method: "GET", Path: path, OperationID: id, MaxBodyBytes: -1, BodyReadTimeout: -1, Responses: map[string]*huma.Response{
		"200":     {Description: "File", Content: content},
		"206":     {Description: "Partial content", Content: content},
		"default": {Description: "Error", Content: map[string]*huma.MediaType{"application/problem+json": {Schema: &huma.Schema{Ref: "#/components/schemas/Problem"}}}},
	}}
}
func (e *Extension) validatePackage(ctx context.Context, q transferQuery, school string, ids []string) ([]object, error) {
	objects := make([]object, 0, len(ids))
	if len(ids) < 1 || len(ids) > 50 {
		return nil, app.Invalid()
	}
	var size int64
	for _, id := range ids {
		if !uuidPattern.MatchString(id) {
			return nil, app.Invalid()
		}
		o, err := e.resolve(ctx, q, lookup{id: id, school: school})
		if err != nil {
			return nil, err
		}
		objects = append(objects, o)
		size += o.size
		if size > 2<<30 {
			return nil, app.NewError(413, "payload_too_large", "Package exceeds limit")
		}
	}
	return objects, nil
}
func (e *Extension) createPackage(ctx context.Context, a *app.API, i *packageInput) (packageResult, error) {
	uid := app.Current(ctx).ID
	opts := app.UserReplay(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: "resources.package:" + uid, Key: i.Key, Request: i, TTL: 10 * time.Minute}, app.UserActiveOnly)
	checkQuota := func(tx pgx.Tx) error {
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM core.resource_packages WHERE owner_id=$1 AND expires_at>now()", uid).Scan(&count); err != nil {
			return err
		}
		if count >= 20 {
			return app.NewError(429, "rate_limited", "Package limit reached")
		}
		return nil
	}

	// A miss rolls back without saving a receipt. Release the user lock and
	// connection before the first remote Stat, even for a 50-file manifest.
	needStat := errors.New("package requires storage preflight")
	result, err := app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (packageResult, error) {
		if err := checkQuota(tx); err != nil {
			return packageResult{}, err
		}
		return packageResult{}, needStat
	})
	if !errors.Is(err, needStat) {
		return result, err
	}
	objects, err := e.validatePackage(ctx, a.Pool(), i.School, i.Body.IDs)
	if err != nil {
		return packageResult{}, err
	}
	keys := make([]string, len(objects))
	drivers := make([]string, len(objects))
	for j, o := range objects {
		keys[j] = o.key
		drivers[j] = o.driver.Kind()
	}

	// Another request may have committed a replay, consumed the quota or
	// withdrawn a version during preflight. Recheck all files at insert time.
	return app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (packageResult, error) {
		var p packageResult
		if err := checkQuota(tx); err != nil {
			return p, err
		}
		err := tx.QueryRow(ctx, `INSERT INTO core.resource_packages(owner_id,school_id,file_ids)
 SELECT $1,school.id,$2 FROM core.schools school WHERE school.slug=$3
 AND NOT EXISTS (
   SELECT FROM unnest($2::uuid[],$4::text[],$5::text[]) AS wanted(id,key,driver)
   WHERE NOT EXISTS (SELECT 1 `+fileTables+` WHERE `+availableFile+` AND `+publicFile+`
     AND s.id=school.id AND f.id=wanted.id AND b.object_key=wanted.key AND b.storage_driver=wanted.driver))
 RETURNING id::text`, uid, i.Body.IDs, i.School, keys, drivers).Scan(&p.ID)
		p.Path = "/api/v1/schools/" + i.School + "/resources/packages/" + p.ID + "/download"
		return p, err
	})
}

func (e *Extension) transfers(a *app.API) {
	for _, action := range []string{"download", "preview"} {
		app.Register(a, streamOp(base+"/{short_code}/files/{file_id}/"+action, action+"ResourceFile"), write, func(ctx context.Context, i *memberFile) (*huma.StreamResponse, error) {
			return e.serve(ctx, a, lookup{id: i.ID, code: i.Code, school: i.School}, i.Range, action == "preview")
		})
	}
	app.Register(a, streamOp(adminPath+"/versions/{version_id}/files/{file_id}/preview", "previewAdminResourceFile"), app.AdminPolicy("moderation.decide", app.ScopeResource), func(ctx context.Context, i *AdminFile) (*huma.StreamResponse, error) {
		return e.serve(ctx, a, lookup{id: i.ID, version: i.Version}, i.Range, true)
	})
	app.Register(a, streamOp(adminPath+"/{id}/versions/{version_id}/files/{file_id}/preview", "previewManagedResourceFile"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, i *struct {
		AdminFile
		Resource string `path:"id" format:"uuid"`
	}) (*huma.StreamResponse, error) {
		return e.serve(ctx, a, lookup{id: i.ID, version: i.Version, resource: i.Resource}, i.Range, true)
	})
	app.Register(a, op("POST", schoolPath+"/packages", "packageResources"), write, func(ctx context.Context, i *packageInput) (*out[packageResult], error) {
		return reply(e.createPackage(ctx, a, i))
	})
	app.Register(a, streamOp(schoolPath+"/packages/{id}/download", "downloadResourcePackage"), write, func(ctx context.Context, i *packageDownload) (*huma.StreamResponse, error) {
		var ids []string
		err := a.Pool().QueryRow(ctx, `SELECT file_ids::text[] FROM core.resource_packages p JOIN core.schools s ON s.id=p.school_id WHERE p.id=$1 AND p.owner_id=$2 AND s.slug=$3 AND expires_at>now()`, i.ID, app.Current(ctx).ID, i.School).Scan(&ids)
		if err != nil {
			return nil, app.ResourceError(err)
		}
		objects, err := e.validatePackage(ctx, a.Pool(), i.School, ids)
		if err != nil {
			return nil, err
		}
		return attachment.Stream("StuHelper.zip", "application/zip", false, 0, -1, 0, false, func(w io.Writer) error {
			z := zip.NewWriter(w)
			for j, o := range objects {
				if err := checkPackageFile(ctx, a.Pool(), ids[j], i.School, o); err != nil {
					return err
				}
				dst, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%02d-%s", j+1, o.name), Method: zip.Store})
				if err != nil {
					return err
				}
				f, err := o.driver.Open(ctx, o.key)
				if err != nil {
					return err
				}
				_, err = io.CopyN(dst, f, o.size)
				_ = f.Close()
				if err != nil {
					return err
				}
			}
			return z.Close()
		}), nil
	})
}
