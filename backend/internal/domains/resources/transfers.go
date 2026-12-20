package resources

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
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
	size            int64
}
type lookup struct{ id, code, school, version, resource string }

func (e *Extension) resolve(ctx context.Context, a *app.API, i lookup) (object, error) {
	var o object
	var s, c, driver string
	err := a.Pool().QueryRow(ctx, `SELECT b.object_key,f.display_name,m.mime_type,b.size_bytes,s.slug,coalesce(p.slug,''),b.storage_driver
 FROM core.resource_files f JOIN core.resource_versions v ON v.id=f.version_id JOIN core.resources r ON r.id=v.resource_id JOIN core.courses c ON c.id=r.course_id
 JOIN core.schools s ON s.id=r.school_id LEFT JOIN core.campuses p ON p.id=r.campus_id
 JOIN core.media_assets m ON m.id=f.media_asset_id JOIN core.media_blobs b ON b.id=m.blob_id
 WHERE f.id=$1::uuid AND m.state='active' AND m.target_id=r.id AND b.state='ready'
 AND (($2='' AND (`+published+`) AND r.active_version_id=v.id AND v.state='published' AND ($3='' OR r.short_code=$3) AND ($4='' OR s.slug=$4))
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
	if !media.ValidName(o.name) {
		return o, app.NotFound()
	}
	if driver != e.Storage.Kind() {
		return o, app.NotFound()
	}
	n, err := e.Storage.Stat(ctx, o.key)
	if errors.Is(err, storage.ErrNotFound) {
		return o, app.NotFound()
	}
	if err != nil {
		return o, err
	}
	if n != o.size {
		return o, storage.ErrStorage
	}
	return o, nil
}
func parseRange(s string, n int64) (int64, int64, error) {
	if s == "" {
		return 0, n, nil
	}
	left, right, ok := strings.Cut(strings.TrimPrefix(s, "bytes="), "-")
	num := func(s string) (int64, bool) { v, err := strconv.ParseUint(s, 10, 63); return int64(v), err == nil }
	if ok && strings.HasPrefix(s, "bytes=") {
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

type timedWriter struct {
	w http.ResponseWriter
	c *http.ResponseController
}

func (w timedWriter) Write(p []byte) (int, error) {
	_ = w.c.SetWriteDeadline(time.Now().Add(time.Minute))
	return w.w.Write(p)
}
func stream(name, typ string, inline bool, start, n, total int64, partial bool, send func(io.Writer) error) *huma.StreamResponse {
	return &huma.StreamResponse{Body: func(c huma.Context) {
		_, w := humachi.Unwrap(c)
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Type", typ)
		disp := "attachment"
		if inline {
			disp = "inline"
			h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		}
		h.Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": name}))
		if n >= 0 {
			h.Set("Content-Length", strconv.FormatInt(n, 10))
			h.Set("Accept-Ranges", "bytes")
		}
		if partial {
			h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, start+n-1, total))
			w.WriteHeader(206)
		}
		if send(timedWriter{w, http.NewResponseController(w)}) != nil {
			panic(http.ErrAbortHandler)
		}
	}}
}
func (e *Extension) serve(ctx context.Context, a *app.API, i lookup, span string, inline bool) (*huma.StreamResponse, error) {
	o, err := e.resolve(ctx, a, i)
	if err != nil {
		return nil, err
	}
	if inline && !media.Safe(o.mime) {
		return nil, app.NewError(415, "unsupported_media_type", "Preview unavailable")
	}
	start, n, err := parseRange(span, o.size)
	if err != nil {
		return nil, err
	}
	var f io.ReadCloser
	if span != "" {
		f, err = e.Storage.OpenRange(ctx, o.key, start, n)
	} else {
		f, err = e.Storage.Open(ctx, o.key)
	}
	if errors.Is(err, storage.ErrNotFound) {
		return nil, app.NotFound()
	}
	if err != nil {
		return nil, err
	}
	return stream(o.name, o.mime, inline, start, n, o.size, span != "", func(w io.Writer) error { defer func() { _ = f.Close() }(); _, err := io.CopyN(w, f, n); return err }), nil
}
func streamOp(path, id string) huma.Operation {
	return huma.Operation{Method: "GET", Path: path, OperationID: id, MaxBodyBytes: -1, BodyReadTimeout: -1}
}
func (e *Extension) validatePackage(ctx context.Context, a *app.API, school string, ids []string) error {
	if len(ids) < 1 || len(ids) > 50 {
		return app.Invalid()
	}
	var size int64
	for _, id := range ids {
		if !uuidPattern.MatchString(id) {
			return app.Invalid()
		}
		o, err := e.resolve(ctx, a, lookup{id: id, school: school})
		if err != nil {
			return err
		}
		size += o.size
		if size > 2<<30 {
			return app.NewError(413, "payload_too_large", "Package exceeds limit")
		}
	}
	return nil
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
		if err := e.validatePackage(ctx, a, i.School, i.Body.IDs); err != nil {
			return nil, err
		}
		var p packageResult
		err := a.Pool().QueryRow(ctx, "INSERT INTO core.resource_packages(owner_id,school_id,file_ids) SELECT $1,id,$2 FROM core.schools WHERE slug=$3 RETURNING id::text", app.Current(ctx).ID, i.Body.IDs, i.School).Scan(&p.ID)
		p.Path = "/api/v1/schools/" + i.School + "/resources/packages/" + p.ID + "/download"
		return reply(p, err)
	})
	app.Register(a, streamOp(schoolPath+"/packages/{id}/download", "downloadResourcePackage"), write, func(ctx context.Context, i *packageDownload) (*huma.StreamResponse, error) {
		var ids []string
		err := a.Pool().QueryRow(ctx, `SELECT file_ids::text[] FROM core.resource_packages p JOIN core.schools s ON s.id=p.school_id WHERE p.id=$1 AND p.owner_id=$2 AND s.slug=$3 AND expires_at>now()`, i.ID, app.Current(ctx).ID, i.School).Scan(&ids)
		if err != nil {
			return nil, app.ResourceError(err)
		}
		if err = e.validatePackage(ctx, a, i.School, ids); err != nil {
			return nil, err
		}
		return stream("StuHelper.zip", "application/zip", false, 0, -1, 0, false, func(w io.Writer) error {
			z := zip.NewWriter(w)
			for j, id := range ids {
				o, err := e.resolve(ctx, a, lookup{id: id, school: i.School})
				if err != nil {
					return err
				}
				dst, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%02d-%s", j+1, o.name), Method: zip.Store})
				if err != nil {
					return err
				}
				f, err := e.Storage.Open(ctx, o.key)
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
