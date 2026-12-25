package resources

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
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
type memberDownloadFile struct {
	FileInput
	Detail
	Ticket string `query:"ticket" maxLength:"1024"`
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
	Ticket string `query:"ticket" maxLength:"1024"`
}

// Both package endpoints may stat up to 50 remote objects before sending headers.
func extendPackageDeadline(ctx huma.Context) []error {
	_, w := humachi.Unwrap(ctx)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	return nil
}
func (*packageInput) Resolve(ctx huma.Context) []error    { return extendPackageDeadline(ctx) }
func (*packageDownload) Resolve(ctx huma.Context) []error { return extendPackageDeadline(ctx) }

type downloadTicketResult struct {
	Path string `json:"download_path"`
}

type downloadTicketInput struct {
	ID   string `path:"file_id" format:"uuid"`
	Detail
}

type object struct {
	key, name, mime, school, code string
	driver                        objectstore.Driver
	size                          int64
}
type lookup struct{ id, code, school, version, resource string }

// A version may be withdrawn while earlier ZIP entries are being sent.
// Check the current grant against the exact immutable object from preflight.
func checkPackageFile(ctx context.Context, q *sqlc.Queries, id, school string, o object) error {
	ok, err := q.CheckPackageFile(ctx, sqlc.CheckPackageFileParams{ID: id, School: school, ObjectKey: o.key, Driver: o.driver.Kind()})
	if err != nil {
		return err
	}
	if !ok {
		return app.NotFound()
	}
	return nil
}

func (e *Extension) resolve(ctx context.Context, q *sqlc.Queries, i lookup) (object, error) {
	var o object
	row, err := q.ResolveResourceFile(ctx, sqlc.ResolveResourceFileParams{
		ID:       i.id,
		Version:  i.version,
		Code:     i.code,
		School:   i.school,
		Resource: i.resource,
	})
	o.key, o.name, o.mime, o.size = row.ObjectKey, row.DisplayName, row.MimeType, row.SizeBytes
	s, c, driver := row.Slug, row.Campus, row.StorageDriver
	o.school = s
	o.code = row.ShortCode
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

func (e *Extension) serve(ctx context.Context, a *app.API, opID string, i lookup, span string, inline bool) (*huma.StreamResponse, error) {
	o, err := e.resolve(ctx, a.Queries(), i)
	if err != nil {
		return nil, err
	}
	if i.version == "" {
		if prob := a.CheckGuardScope(ctx, opID, o.school); prob != nil {
			return nil, prob
		}
		if prob := a.CheckEligibility(ctx, app.EligibilityInput{
			Action:    "resources.download.public",
			School:    o.school,
			Principal: app.Current(ctx),
			Operation: opID,
		}); prob != nil {
			return nil, prob
		}
		entAction := "resource.download"
		if inline {
			entAction = "resource.preview"
		}
		if prob := a.CheckEntitlement(ctx, app.EntitlementInput{
			Action:       entAction,
			School:       o.school,
			ResourceCode: o.code,
			FileIDs:      []string{i.id},
			Principal:    app.Current(ctx),
		}); prob != nil {
			return nil, prob
		}
	}
	if inline && !attachment.Safe(o.mime) {
		return nil, app.NewError(415, "unsupported_media_type", "Preview unavailable")
	}
	if i.version == "" {
		res, transformed, err := a.TransformFile(ctx, app.FileTransferInput{
			School:       o.school,
			ResourceCode: o.code,
			FileID:       i.id,
			FileName:     o.name,
			MimeType:     o.mime,
			Size:         o.size,
			Inline:       inline,
			Principal:    app.Current(ctx),
		}, func() (io.ReadCloser, error) {
			return o.driver.Open(ctx, o.key)
		})
		if err != nil {
			return nil, err
		}
		if transformed {
			return attachment.StreamNoRange(o.name, o.mime, inline, res.Size, func(w io.Writer) error {
				defer func() { _ = res.Body.Close() }()
				written, copyErr := io.CopyN(w, res.Body, res.Size)
				if res.OnFinish != nil {
					outcome := app.FileTransferOutcome{
						BytesWritten: written,
						Status:       http.StatusOK,
					}
					if copyErr == nil {
						outcome.Completed = true
					} else if errors.Is(ctx.Err(), context.Canceled) {
						outcome.Aborted = true
						outcome.Status = 499
					} else {
						outcome.Status = http.StatusInternalServerError
					}
					res.OnFinish(context.WithoutCancel(ctx), outcome)
				}
				return copyErr
			}), nil
		}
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
	mime := "application/octet-stream"
	if id == "downloadResourcePackage" {
		mime = "application/zip"
	}
	content := map[string]*huma.MediaType{mime: {Schema: &huma.Schema{Type: "string", Format: "binary"}}}
	responses := map[string]*huma.Response{
		"200":     {Description: "File", Content: content},
		"default": {Description: "Error", Content: map[string]*huma.MediaType{"application/problem+json": {Schema: &huma.Schema{Ref: "#/components/schemas/Problem"}}}},
	}
	if id != "downloadResourcePackage" {
		responses["206"] = &huma.Response{Description: "Partial content", Content: content}
	}
	return huma.Operation{Method: "GET", Path: path, OperationID: id, MaxBodyBytes: -1, BodyReadTimeout: -1, Responses: responses}
}
func (e *Extension) validatePackage(ctx context.Context, q *sqlc.Queries, school string, ids []string) ([]object, error) {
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
		count, err := sqlc.New(tx).CountResourcePackages(ctx, uid)
		if err != nil {
			return err
		}
		if count >= 20 {
			return app.NewError(429, "rate_limited", "Package limit reached")
		}
		return nil
	}

	sign := func(p packageResult, err error) (packageResult, error) {
		if err != nil {
			return p, err
		}
		basePath, _, _ := strings.Cut(p.Path, "?")
		tok, tokErr := a.MintDownloadTicket(uid, basePath, time.Minute)
		if tokErr != nil {
			return packageResult{}, tokErr
		}
		p.Path = basePath + "?ticket=" + url.QueryEscape(tok)
		return p, nil
	}

	if prob := a.CheckEligibility(ctx, app.EligibilityInput{
		Action:    "resources.download.public",
		School:    i.School,
		Principal: app.Current(ctx),
		Operation: "packageResources",
	}); prob != nil {
		return packageResult{}, prob
	}
	if prob := a.CheckEntitlement(ctx, app.EntitlementInput{
		Action:    "resource.package",
		School:    i.School,
		FileIDs:   i.Body.IDs,
		Principal: app.Current(ctx),
	}); prob != nil {
		return packageResult{}, prob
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
		return sign(result, err)
	}
	objects, err := e.validatePackage(ctx, a.Queries(), i.School, i.Body.IDs)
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
	// Persist the stable ticketless download path in the idempotency receipt and
	// mint a fresh short-lived ticket on every authorized response.
	p, err := app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (packageResult, error) {
		var p packageResult
		if err := checkQuota(tx); err != nil {
			return p, err
		}
		var err error
		p.ID, err = sqlc.New(tx).CreateResourcePackage(ctx, sqlc.CreateResourcePackageParams{
			Uid:     uid,
			Ids:     i.Body.IDs,
			School:  i.School,
			Keys:    keys,
			Drivers: drivers,
		})
		p.Path = "/api/v1/schools/" + i.School + "/resources/packages/" + p.ID + "/download"
		return p, err
	})
	return sign(p, err)
}

type countingWriter struct {
	w       io.Writer
	written int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.written += int64(n)
	return n, err
}

type packageEntryFinish struct {
	onFinish func(context.Context, app.FileTransferOutcome)
	size     int64
	flushed  bool
}

func (e *Extension) transfers(a *app.API) {
	app.Register(a, streamOp(base+"/{short_code}/files/{file_id}/download", "downloadResourceFile"), write, func(ctx context.Context, i *memberDownloadFile) (*huma.StreamResponse, error) {
		return e.serve(ctx, a, "downloadResourceFile", lookup{id: i.ID, code: i.Code, school: i.School}, i.Range, false)
	})
	app.Register(a, streamOp(base+"/{short_code}/files/{file_id}/preview", "previewResourceFile"), write, func(ctx context.Context, i *memberFile) (*huma.StreamResponse, error) {
		return e.serve(ctx, a, "previewResourceFile", lookup{id: i.ID, code: i.Code, school: i.School}, i.Range, true)
	})
	app.Register(a, op("POST", base+"/{short_code}/files/{file_id}/download-ticket", "createResourceFileDownloadTicket"), write, func(ctx context.Context, i *downloadTicketInput) (*out[downloadTicketResult], error) {
		o, err := e.resolve(ctx, a.Queries(), lookup{id: i.ID, code: i.Code, school: i.School})
		if err != nil {
			return nil, err
		}
		if prob := a.CheckGuardScope(ctx, "createResourceFileDownloadTicket", o.school); prob != nil {
			return nil, prob
		}
		dlPath := base + "/" + i.Code + "/files/" + i.ID + "/download"
		tok, err := a.MintDownloadTicket(app.Current(ctx).ID, dlPath, time.Minute)
		if err != nil {
			return nil, err
		}
		return reply(downloadTicketResult{Path: dlPath + "?ticket=" + url.QueryEscape(tok)}, nil)
	})
	app.Register(a, streamOp(adminPath+"/versions/{version_id}/files/{file_id}/preview", "previewAdminResourceFile"), app.AdminPolicy("moderation.decide", app.ScopeResource), func(ctx context.Context, i *AdminFile) (*huma.StreamResponse, error) {
		return e.serve(ctx, a, "previewAdminResourceFile", lookup{id: i.ID, version: i.Version}, i.Range, true)
	})
	app.Register(a, streamOp(adminPath+"/{id}/versions/{version_id}/files/{file_id}/preview", "previewManagedResourceFile"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, i *struct {
		AdminFile
		Resource string `path:"id" format:"uuid"`
	}) (*huma.StreamResponse, error) {
		return e.serve(ctx, a, "previewManagedResourceFile", lookup{id: i.ID, version: i.Version, resource: i.Resource}, i.Range, true)
	})
	app.Register(a, op("POST", schoolPath+"/packages", "packageResources"), write, func(ctx context.Context, i *packageInput) (*out[packageResult], error) {
		return reply(e.createPackage(ctx, a, i))
	})
	app.Register(a, streamOp(schoolPath+"/packages/{id}/download", "downloadResourcePackage"), write, func(ctx context.Context, i *packageDownload) (*huma.StreamResponse, error) {
		ids, err := a.Queries().ResourcePackageFiles(ctx, sqlc.ResourcePackageFilesParams{ID: i.ID, Uid: app.Current(ctx).ID, School: i.School})
		if err != nil {
			return nil, app.ResourceError(err)
		}
		objects, err := e.validatePackage(ctx, a.Queries(), i.School, ids)
		if err != nil {
			return nil, err
		}
		return attachment.Stream("StuHelper.zip", "application/zip", false, 0, -1, 0, false, func(w io.Writer) (streamErr error) {
			cw := &countingWriter{w: w}
			z := zip.NewWriter(cw)
			principal := app.Current(ctx)
			var finishes []packageEntryFinish
			defer func() {
				for _, entry := range finishes {
					var delivered int64
					if entry.flushed && cw.written > 0 {
						delivered = entry.size
					}
					outcome := app.FileTransferOutcome{
						BytesWritten: delivered,
						Status:       http.StatusOK,
					}
					if streamErr == nil {
						outcome.Completed = true
					} else if errors.Is(ctx.Err(), context.Canceled) {
						outcome.Aborted = true
						outcome.Status = 499
					} else {
						outcome.Status = http.StatusInternalServerError
					}
					entry.onFinish(context.WithoutCancel(ctx), outcome)
				}
			}()
			for j, o := range objects {
				if err := checkPackageFile(ctx, a.Queries(), ids[j], i.School, o); err != nil {
					return err
				}
				var src io.ReadCloser
				var entrySize int64
				var onFinish func(context.Context, app.FileTransferOutcome)
				res, transformed, err := a.TransformFile(ctx, app.FileTransferInput{
					School:       o.school,
					ResourceCode: o.code,
					FileID:       ids[j],
					FileName:     o.name,
					MimeType:     o.mime,
					Size:         o.size,
					Inline:       false,
					InPackage:    true,
					Principal:    principal,
				}, func() (io.ReadCloser, error) {
					return o.driver.Open(ctx, o.key)
				})
				if err != nil {
					return err
				}
				if transformed {
					src = res.Body
					entrySize = res.Size
					onFinish = res.OnFinish
				} else {
					src, err = o.driver.Open(ctx, o.key)
					if err != nil {
						return err
					}
					entrySize = o.size
				}
				dst, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%02d-%s", j+1, o.name), Method: zip.Store})
				if err != nil {
					_ = src.Close()
					if onFinish != nil {
						finishes = append(finishes, packageEntryFinish{onFinish: onFinish, size: entrySize})
					}
					return err
				}
				_, copyErr := io.CopyN(dst, src, entrySize)
				_ = src.Close()
				if copyErr != nil {
					if onFinish != nil {
						finishes = append(finishes, packageEntryFinish{onFinish: onFinish, size: entrySize})
					}
					return copyErr
				}
				if err := z.Flush(); err != nil {
					if onFinish != nil {
						finishes = append(finishes, packageEntryFinish{onFinish: onFinish, size: entrySize})
					}
					return err
				}
				if onFinish != nil {
					finishes = append(finishes, packageEntryFinish{onFinish: onFinish, size: entrySize, flushed: true})
				}
			}
			return z.Close()
		}), nil
	})
}
