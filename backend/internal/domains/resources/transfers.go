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
	"github.com/StuHelper/stuhelper/backend/internal/pdfpreview"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/jackc/pgx/v5"
)

type FileInput struct {
	ID    string `path:"file_id" format:"uuid"`
	Range string `header:"Range"`
}

type PDFPageInput struct {
	PDFPage    int `query:"pdf_page" minimum:"1" maximum:"10000" doc:"Return one PDF page as PNG (1-based). Cannot be combined with Range. Omit to preview the file itself."`
	controller *http.ResponseController
}

// An empty or ambiguous page selector must never fall back to the full file.
func (in *PDFPageInput) Resolve(ctx huma.Context) []error {
	query, err := url.ParseQuery(ctx.URL().RawQuery)
	if err != nil {
		return []error{app.Invalid()}
	}
	if pages, ok := query["pdf_page"]; ok {
		r, w := humachi.Unwrap(ctx)
		if len(pages) != 1 || in.PDFPage < 1 || len(r.Header.Values("Range")) != 0 {
			return []error{app.Invalid()}
		}
		in.controller = http.NewResponseController(w)
	}
	return nil
}

type memberDownloadFile struct {
	FileInput
	Detail
	Ticket string `query:"ticket" maxLength:"1024"`
}
type AdminFile struct {
	FileInput
	Version string `path:"version_id" format:"uuid"`
	PDFPageInput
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
	ID string `path:"file_id" format:"uuid"`
	Detail
}

type object struct {
	sqlc.ResolveResourceFileRow
	id string
}
type lookup struct{ id, code, school, version, resource string }

func checkTransferFile(ctx context.Context, q *sqlc.Queries, o object) error {
	ok, err := q.CheckPackageFile(ctx, sqlc.CheckPackageFileParams{ID: o.id, School: o.Slug, ObjectKey: o.ObjectKey, Driver: o.StorageDriver})
	if err != nil {
		return err
	}
	if !ok {
		return app.NotFound()
	}
	return nil
}

func resolve(ctx context.Context, q *sqlc.Queries, i lookup) (object, error) {
	row, err := q.ResolveResourceFile(ctx, sqlc.ResolveResourceFileParams{
		ID: i.id, Version: i.version, Code: i.code, School: i.school, Resource: i.resource,
	})
	if err != nil {
		return object{}, app.ResourceError(err)
	}
	if i.version != "" {
		permission := "moderation.decide"
		if i.resource != "" {
			permission = moderate
		}
		if !app.CurrentSession(ctx).Allows(permission, scope(row.Slug, row.Campus)) {
			return object{}, app.Forbidden()
		}
	}
	if !attachment.ValidName(row.DisplayName) {
		return object{}, app.NotFound()
	}
	return object{row, i.id}, nil
}

func packageLimit(ctx context.Context, q *sqlc.Queries) (int64, error) {
	rows, err := q.Settings(ctx, "")
	if err != nil {
		return 0, err
	}
	settings, err := app.ResolvePolicies(rows, "", []app.Definition{bundleBytes})
	if err != nil {
		return 0, err
	}
	n, _ := app.PolicyValue(settings, bundleBytes)
	return int64(n), nil
}

func packageTooLarge() error { return app.NewError(413, "payload_too_large", "Package exceeds limit") }

// Resolve authoritative scope and access inside the same short transaction.
// Package rights are evaluated on the entire manifest, including every ID.
func authorizeResourceTransfer(ctx context.Context, tx pgx.Tx, a *app.API, opID string, files []lookup) ([]object, error) {
	if len(files) < 1 || len(files) > 50 {
		return nil, app.Invalid()
	}
	q := sqlc.New(tx)
	pack := opID == "packageResources" || opID == "downloadResourcePackage"
	objects := make([]object, len(files))
	principal := app.Current(ctx)
	grant := app.EntitlementInput{Action: "resource.download", Principal: principal}
	if pack {
		grant.Action = "resource.package"
	}
	var maxPackageBytes int64
	if pack {
		var err error
		maxPackageBytes, err = packageLimit(ctx, q)
		if err != nil {
			return nil, err
		}
	}
	levels := map[string]bool{}
	var total int64
	for j, i := range files {
		if !uuidPattern.MatchString(i.id) || i.version != "" {
			return nil, app.Invalid()
		}
		o, err := resolve(ctx, q, i)
		if err != nil {
			return nil, err
		}
		if j == 0 {
			grant.School = o.Slug
			if prob := a.CheckGuardScope(ctx, opID, o.Slug); prob != nil {
				return nil, prob
			}
		} else if grant.School != o.Slug {
			return nil, app.NotFound()
		}
		if !levels[o.Access] {
			if prob := a.CheckEligibility(ctx, app.EligibilityInput{Action: "resources.download." + o.Access, School: o.Slug, Principal: principal, Operation: opID}); prob != nil {
				return nil, prob
			}
			levels[o.Access] = true
		}
		if pack && o.SizeBytes > maxPackageBytes-total {
			return nil, packageTooLarge()
		}
		total += o.SizeBytes
		objects[j] = o
		grant.FileIDs = append(grant.FileIDs, i.id)
		if !pack {
			grant.ResourceID, grant.ResourceCode = o.ResourceID, o.ShortCode
		}
	}
	if prob := a.CheckEntitlement(ctx, grant); prob != nil {
		if pack && prob.Code == "entitlement_required" {
			prob.Status = http.StatusPaymentRequired
			prob.Title = http.StatusText(prob.Status)
		}
		return nil, prob
	}
	return objects, nil
}

func (e *Extension) stat(ctx context.Context, a *app.API, objects []object) error {
	for _, o := range objects {
		n, err := e.Storage.StatBlob(ctx, a.Pool(), o.BlobID)
		if errors.Is(err, objectstore.ErrNotFound) {
			return app.NotFound()
		}
		if err != nil {
			return err
		}
		if n != o.SizeBytes {
			return objectstore.ErrStorage
		}
	}
	return nil
}

func (e *Extension) single(ctx context.Context, a *app.API, opID string, i lookup) (object, error) {
	var o object
	if i.version != "" {
		var err error
		o, err = resolve(ctx, a.Queries(), i)
		if err != nil {
			return o, err
		}
	} else {
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			objects, err := authorizeResourceTransfer(ctx, tx, a, opID, []lookup{i})
			if err == nil {
				o = objects[0]
			}
			return err
		})
		if err != nil {
			return o, err
		}
	}
	return o, e.stat(ctx, a, []object{o})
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

type downloadSigner interface {
	SignedDownload(context.Context, string, string) (string, error)
}

func (e *Extension) prepare(ctx context.Context, cancel context.CancelFunc, a *app.API, o object, in app.FileTransferInput) (*app.FileTransferResult, error) {
	in.School, in.ResourceCode = o.Slug, o.ShortCode
	in.FileID, in.FileName = o.id, o.DisplayName
	in.MimeType, in.Size = o.MimeType, o.SizeBytes
	in.Principal, in.CancelTransfer = app.Current(ctx), cancel
	res, _, err := a.TransformFile(ctx, in, func() (io.ReadCloser, error) { return e.Storage.OpenBlob(ctx, a.Pool(), o.BlobID) })
	return res, transferError(ctx, err)
}

// A hook may cancel only the transfer's child context. The outer HTTP
// handler cannot infer cancellation from the still-live parent request.
func transferError(ctx context.Context, err error) error {
	var status huma.StatusError
	if ctx.Err() != nil && !errors.As(err, &status) {
		return app.TransientError(ctx, "resourceTransfer", ctx.Err())
	}
	return err
}

// CopyN discards errors accompanying the last byte, including write errors.
func copyExact(dst io.Writer, src io.Reader, size int64) (int64, error) {
	n, err := io.Copy(dst, io.LimitReader(src, size))
	if err == nil && n != size {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

func writeTransformed(ctx context.Context, w io.Writer, res *app.FileTransferResult) error {
	var n int64
	err := http.ErrAbortHandler
	defer func() { finish(ctx, res, n, err) }()
	n, err = copyExact(w, transferReader{ctx, res.Body}, res.Size)
	return err
}

func finish(ctx context.Context, res *app.FileTransferResult, written int64, err error) {
	if res == nil {
		return
	}
	if res.Body != nil {
		_ = res.Body.Close()
	}
	if res.OnFinish == nil {
		return
	}
	out := app.FileTransferOutcome{Completed: err == nil, BytesWritten: written, Status: http.StatusOK}
	if err != nil {
		var status huma.StatusError
		switch {
		case errors.As(err, &status):
			out.Status = status.GetStatus()
			out.Aborted = out.Status == 499
		case ctx.Err() != nil:
			out.Status, out.Aborted = 499, true
		default:
			out.Status = http.StatusInternalServerError
		}
	}
	res.OnFinish(context.WithoutCancel(ctx), out)
}

// Local and already-transformed readers need not observe the storage context.
type transferReader struct {
	ctx context.Context
	r   io.Reader
}

func (r transferReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.r.Read(p)
	if cause := r.ctx.Err(); cause != nil {
		return 0, cause
	}
	return n, err
}

func (e *Extension) prepareMember(ctx context.Context, cancel context.CancelFunc, a *app.API, o object) (*app.FileTransferResult, error) {
	res, err := e.prepare(ctx, cancel, a, o, app.FileTransferInput{})
	if err == nil {
		err = checkTransferFile(ctx, a.Queries(), o)
	}
	return res, transferError(ctx, err)
}

func (e *Extension) serve(ctx context.Context, a *app.API, opID string, i lookup, span string, page PDFPageInput) (*huma.StreamResponse, error) {
	o, err := e.single(ctx, a, opID, i)
	if err != nil {
		return nil, err
	}
	inline := i.version != ""
	if inline && !attachment.Safe(o.MimeType) {
		return nil, app.NewError(415, "unsupported_media_type", "Preview unavailable")
	}
	if inline && page.PDFPage != 0 {
		return e.servePDFPage(ctx, a, opID, i, o, page)
	}
	ctx, cancel := context.WithCancel(ctx)
	if !inline {
		res, err := e.prepareMember(ctx, cancel, a, o)
		if err != nil {
			finish(ctx, res, 0, err)
			cancel()
			return nil, err
		}
		if res != nil {
			return attachment.StreamNoRange(o.DisplayName, o.MimeType, false, res.Size, func(w io.Writer) error {
				defer cancel()
				return writeTransformed(ctx, w, res)
			}, res.DeliveryPurpose), nil
		}
	}
	start, n, err := parseRange(span, o.SizeBytes)
	if err != nil {
		cancel()
		return nil, err
	}
	// Mini Programs need the original delivery headers before they may
	// write a chunk. Keep their authorized response on the API origin.
	if !inline && o.Access == "public" && o.ProtectionClass == objectstore.ProtectionStandard &&
		app.CurrentSession(ctx).ClientKind != "miniprogram" {
		driver, _ := e.Storage.ForDriver(o.StorageDriver)
		if signer, ok := driver.(downloadSigner); ok {
			location, err := signer.SignedDownload(ctx, o.ObjectKey, o.DisplayName)
			if err != nil {
				cancel()
				return nil, err
			}
			if location != "" {
				cancel()
				return &huma.StreamResponse{Body: func(c huma.Context) {
					c.SetHeader("Cache-Control", "no-store")
					app.SetDeliveryPurpose(c)
					c.SetHeader("Referrer-Policy", "no-referrer")
					c.SetHeader("Location", location)
					c.SetStatus(http.StatusTemporaryRedirect)
				}}, nil
			}
		}
	}
	var f io.ReadCloser
	if span != "" {
		f, err = e.Storage.OpenBlobRange(ctx, a.Pool(), o.BlobID, start, n)
	} else {
		f, err = e.Storage.OpenBlob(ctx, a.Pool(), o.BlobID)
	}
	if err != nil {
		cancel()
		if errors.Is(err, objectstore.ErrNotFound) {
			return nil, app.NotFound()
		}
		return nil, err
	}
	return attachment.Stream(o.DisplayName, o.MimeType, inline, start, n, o.SizeBytes, span != "", func(w io.Writer) error {
		defer cancel()
		defer func() { _ = f.Close() }()
		_, err := copyExact(w, transferReader{ctx, f}, n)
		return err
	}), nil
}

const pdfPagesHeader = "X-StuHelper-PDF-Pages"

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
	if id == "downloadResourceFile" {
		responses["307"] = &huma.Response{Description: "Short-lived signed download"}
	}
	if id != "downloadResourcePackage" {
		responses["206"] = &huma.Response{Description: "Partial content", Content: content}
	}
	if id == "previewAdminResourceFile" || id == "previewManagedResourceFile" {
		responses["200"] = &huma.Response{
			Description: "File preview or one rendered PNG page when pdf_page is supplied",
			Content: map[string]*huma.MediaType{
				mime:        content[mime],
				"image/png": {Schema: &huma.Schema{Type: "string", Format: "binary"}},
			},
			Headers: map[string]*huma.Param{
				pdfPagesHeader: {Description: "Total PDF pages, only for pdf_page responses", Schema: &huma.Schema{Type: "integer", Minimum: new(float64(1)), Maximum: new(float64(pdfpreview.MaxPages))}},
			},
		}
	}
	purpose := app.DeliveryMemoryOnly
	if id == "downloadResourceFile" || id == "downloadResourcePackage" {
		purpose = app.DeliveryExplicitExport
		responses["200"].Headers = map[string]*huma.Param{app.StreamStatusHeader: app.FullStreamHeader()}
	}
	return app.MediaOperation(huma.Operation{Method: "GET", Path: path, OperationID: id, MaxBodyBytes: -1, BodyReadTimeout: -1, Responses: responses}, purpose)
}
func packageLookups(school string, ids []string) []lookup {
	files := make([]lookup, len(ids))
	for j, id := range ids {
		files[j] = lookup{id: id, school: school}
	}
	return files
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

	files := packageLookups(i.School, i.Body.IDs)
	var objects []object
	authorize := func(tx pgx.Tx) error {
		var err error
		objects, err = authorizeResourceTransfer(ctx, tx, a, "packageResources", files)
		return err
	}
	opts.AuthorizeReplay = func(tx pgx.Tx, _ []byte) error { return authorize(tx) }
	// A miss rolls back without saving a receipt. Release the user lock and
	// connection before the first remote Stat, even for a 50-file manifest.
	needStat := errors.New("package requires storage preflight")
	result, err := app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (packageResult, error) {
		if err := checkQuota(tx); err != nil {
			return packageResult{}, err
		}
		if err := authorize(tx); err != nil {
			return packageResult{}, err
		}
		return packageResult{}, needStat
	})
	if !errors.Is(err, needStat) {
		return sign(result, err)
	}
	if err := e.stat(ctx, a, objects); err != nil {
		return packageResult{}, err
	}
	keys := make([]string, len(objects))
	drivers := make([]string, len(objects))
	for j, o := range objects {
		keys[j] = o.ObjectKey
		drivers[j] = o.StorageDriver
	}

	// Another request may have committed a replay, consumed the quota or
	// withdrawn a version during preflight. Recheck all files at insert time.
	// Persist the stable ticketless download path in the idempotency receipt and
	// mint a fresh short-lived ticket on every authorized response.
	p, err := app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (packageResult, error) {
		var p packageResult
		if err := authorize(tx); err != nil {
			return p, err
		}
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

func (e *Extension) transfers(a *app.API) {
	app.Register(a, streamOp(base+"/{short_code}/files/{file_id}/download", "downloadResourceFile"), write, func(ctx context.Context, i *memberDownloadFile) (*huma.StreamResponse, error) {
		return e.serve(ctx, a, "downloadResourceFile", lookup{id: i.ID, code: i.Code, school: i.School}, i.Range, PDFPageInput{})
	})
	app.Register(a, op("POST", base+"/{short_code}/files/{file_id}/download-ticket", "createResourceFileDownloadTicket"), write, func(ctx context.Context, i *downloadTicketInput) (*out[downloadTicketResult], error) {
		_, err := e.single(ctx, a, "createResourceFileDownloadTicket", lookup{id: i.ID, code: i.Code, school: i.School})
		if err != nil {
			return nil, err
		}
		dlPath := base + "/" + i.Code + "/files/" + i.ID + "/download"
		tok, err := a.MintDownloadTicket(app.Current(ctx).ID, dlPath, time.Minute)
		if err != nil {
			return nil, err
		}
		return reply(downloadTicketResult{Path: dlPath + "?ticket=" + url.QueryEscape(tok)}, nil)
	})
	app.Register(a, streamOp(adminPath+"/versions/{version_id}/files/{file_id}/preview", "previewAdminResourceFile"), app.AdminPolicy("moderation.decide", app.ScopeResource), func(ctx context.Context, i *AdminFile) (*huma.StreamResponse, error) {
		return e.serve(ctx, a, "previewAdminResourceFile", lookup{id: i.ID, version: i.Version}, i.Range, i.PDFPageInput)
	})
	app.Register(a, streamOp(adminPath+"/{id}/versions/{version_id}/files/{file_id}/preview", "previewManagedResourceFile"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, i *struct {
		AdminFile
		Resource string `path:"id" format:"uuid"`
	}) (*huma.StreamResponse, error) {
		return e.serve(ctx, a, "previewManagedResourceFile", lookup{id: i.ID, version: i.Version, resource: i.Resource}, i.Range, i.PDFPageInput)
	})
	app.Register(a, op("POST", schoolPath+"/packages", "packageResources"), write, func(ctx context.Context, i *packageInput) (*out[packageResult], error) {
		return reply(e.createPackage(ctx, a, i))
	})
	app.Register(a, streamOp(schoolPath+"/packages/{id}/download", "downloadResourcePackage"), write, func(ctx context.Context, i *packageDownload) (*huma.StreamResponse, error) {
		return e.downloadPackage(ctx, a, i)
	})
}

type packageEntry struct {
	object
	result        *app.FileTransferResult
	size, written int64
}

// ZIP Store writes uncompressed payload bytes, but buffers short writes.
// Track what reached the response writer if the final flush fails.
type packageOutput struct {
	io.Writer
	written int64
}

func (w *packageOutput) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	w.written += int64(n)
	return n, err
}

func (e *Extension) downloadPackage(ctx context.Context, a *app.API, i *packageDownload) (*huma.StreamResponse, error) {
	var objects []object
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		ids, err := sqlc.New(tx).ResourcePackageFiles(ctx, sqlc.ResourcePackageFilesParams{ID: i.ID, Uid: app.Current(ctx).ID, School: i.School})
		if err != nil {
			return app.ResourceError(err)
		}
		objects, err = authorizeResourceTransfer(ctx, tx, a, "downloadResourcePackage", packageLookups(i.School, ids))
		return err
	})
	if err != nil {
		return nil, err
	}
	if err = e.stat(ctx, a, objects); err != nil {
		return nil, err
	}

	// Reserve all entries on the shared request before returning a stream.
	// Roll back earlier reservations even if a later hook rejects the manifest.
	ctx, cancel := context.WithCancel(ctx)
	maxPackageBytes, err := packageLimit(ctx, a.Queries())
	if err != nil {
		cancel()
		return nil, err
	}
	entries := make([]packageEntry, len(objects))
	release := func(err error) {
		defer cancel()
		for _, entry := range entries {
			finish(ctx, entry.result, entry.written, err)
		}
	}
	// Any panic during a later reservation must also unwind earlier hooks.
	reserved := false
	prepareErr := http.ErrAbortHandler
	defer func() {
		if !reserved {
			release(prepareErr)
		}
	}()
	purpose := app.DeliveryExplicitExport
	var total int64
	for j, o := range objects {
		if err = checkTransferFile(ctx, a.Queries(), o); err != nil {
			prepareErr = transferError(ctx, err)
			return nil, prepareErr
		}
		res, err := e.prepare(ctx, cancel, a, o, app.FileTransferInput{InPackage: true})
		entry := packageEntry{object: o, result: res, size: o.SizeBytes}
		if res != nil {
			entry.size = res.Size
			purpose = purpose.Tighten(res.DeliveryPurpose)
		}
		entries[j] = entry
		if err == nil && entry.size > maxPackageBytes-total {
			err = packageTooLarge()
		}
		if err != nil {
			prepareErr = transferError(ctx, err)
			return nil, prepareErr
		}
		total += entry.size
	}
	reserved = true
	return attachment.Stream("StuHelper.zip", "application/zip", false, 0, -1, 0, false, func(w io.Writer) error {
		streamErr := http.ErrAbortHandler
		defer func() { release(streamErr) }()
		output := &packageOutput{Writer: w}
		z := zip.NewWriter(output)
		for j := range entries {
			if err := e.writeEntry(ctx, a, z, output, j+1, &entries[j]); err != nil {
				streamErr = err
				return err
			}
		}
		streamErr = z.Close()
		return streamErr
	}, purpose), nil
}

func (e *Extension) writeEntry(ctx context.Context, a *app.API, z *zip.Writer, output *packageOutput, number int, entry *packageEntry) error {
	// Publication may be withdrawn while earlier entries are being sent.
	if err := checkTransferFile(ctx, a.Queries(), entry.object); err != nil {
		return err
	}
	var src io.Reader
	if entry.result != nil {
		body := entry.result.Body
		src = body
		entry.result.Body = nil
		defer func() { _ = body.Close() }()
	} else {
		f, err := e.Storage.OpenBlob(ctx, a.Pool(), entry.BlobID)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		src = f
	}
	dst, err := z.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%02d-%s", number, entry.DisplayName), Method: zip.Store})
	if err != nil {
		return err
	}
	// Flush the ZIP header separately so a failed header never counts as payload.
	if err := z.Flush(); err != nil {
		return err
	}
	output.written = 0
	_, err = copyExact(dst, transferReader{ctx, src}, entry.size)
	if err == nil {
		err = z.Flush()
	}
	entry.written = output.written
	return err
}
