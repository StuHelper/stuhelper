package resources

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/StuHelper/stuhelper/backend/internal/pdfpreview"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/StuHelper/stuhelper/backend/internal/testpdf"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
)

func TestPDFPageQuery(t *testing.T) {
	// Exercise Huma's parameter binding and Resolve together, without storage.
	a := app.NewAPI(app.Config{})
	policy := app.RoutePolicy{Auth: app.Public, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Exempt}
	app.Register(a, op("GET", "/parse/{short_code}/{file_id}", "parsePDFPage"), policy, func(ctx context.Context, in *memberFile) (*out[int], error) {
		if (in.controller != nil) != (in.PDFPage > 0) {
			t.Fatal("only a paged preview should receive the HTTP deadline controller")
		}
		return reply(in.PDFPage, nil)
	})
	for _, tc := range []struct {
		query string
		span  string
		want  int
	}{
		{"", "bytes=1-2", 0},
		{"school=test", "", 0},
		{"pdf_page=1", "", 1},
		{"pdf_page=10000", "", pdfpreview.MaxPages},
		{"pdf_page=1", "bytes=0-", -1},
		{"pdf_page", "", -1},
		{"pdf_page=", "", -1},
		{"pdf_page=1&pdf_page=2", "", -1},
		{"pdf_page=0", "", -1},
		{"pdf_page=-1", "", -1},
		{"pdf_page=1.5", "", -1},
		{"pdf_page=10001", "", -1},
		{"pdf_page=%ZZ", "", -1},
	} {
		r := httptest.NewRequest("GET", "/parse/1234567890/00000000-0000-4000-8000-000000000001?"+tc.query, nil)
		if tc.span != "" {
			r.Header.Set("Range", tc.span)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if tc.want < 0 {
			if w.Code != 422 {
				t.Errorf("%+v: got %d %s", tc, w.Code, w.Body)
			}
		} else if w.Code != 200 || string(bytes.TrimSpace(w.Body.Bytes())) != strconv.Itoa(tc.want) {
			t.Errorf("%+v: got %d %s", tc, w.Code, w.Body)
		}
	}
}

func TestPDFPageContractIsPreviewOnly(t *testing.T) {
	for _, id := range []string{"previewResourceFile", "downloadResourceFile", "previewAdminResourceFile", "previewManagedResourceFile", "downloadResourcePackage"} {
		for status, response := range streamOp("/", id).Responses {
			want := id != "downloadResourceFile" && id != "downloadResourcePackage" && status == "200"
			header := response.Headers[pdfPagesHeader]
			if (header != nil) != want || (response.Content["image/png"] != nil) != want {
				t.Fatal(id, status)
			}
			if want && (header.Required || header.Schema.Type != "integer" || *header.Schema.Maximum != pdfpreview.MaxPages) {
				t.Fatal(header)
			}
		}
	}
}

func TestPDFPageAdmission(t *testing.T) {
	e := &Extension{}
	o := object{}
	for _, tc := range []struct {
		mime string
		size int64
		want int
	}{
		{"text/plain", 10, 415},
		{"application/pdf", pdfpreview.MaxSourceBytes + 1, 413},
		{"application/pdf", 10, 429},
	} {
		o.MimeType, o.SizeBytes = tc.mime, tc.size
		if tc.want == 429 {
			pdfSlot.Lock()
			defer pdfSlot.Unlock()
		}
		resp, err := e.servePDFPage(t.Context(), nil, "previewResourceFile", lookup{}, o, PDFPageInput{PDFPage: 1})
		var status huma.StatusError
		if resp != nil || !errors.As(err, &status) || status.GetStatus() != tc.want {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}

func TestPDFPageCanceledBeforeTransfer(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	o := object{}
	o.MimeType, o.SizeBytes = "application/pdf", 10
	resp, err := (&Extension{}).servePDFPage(ctx, nil, "previewResourceFile", lookup{}, o, PDFPageInput{PDFPage: 1})
	if resp != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request reached the transfer: %v", err)
	}
	if !pdfSlot.TryLock() {
		t.Fatal("canceled wait retained the PDF slot")
	}
	pdfSlot.Unlock()
}

type pdfTransferBody struct {
	*bytes.Reader
	closed   int
	finished chan app.FileTransferOutcome
}

func (r *pdfTransferBody) Close() error { r.closed++; return nil }

func (r *pdfTransferBody) TransformFile(ctx context.Context, _ app.FileTransferInput, _ func() (io.ReadCloser, error)) (*app.FileTransferResult, bool, error) {
	if !pdfpreview.Warm() {
		return nil, true, errors.New("transfer reserved before PDF initialization")
	}
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 30*time.Second {
		return nil, true, errors.New("unexpected PDF transfer budget")
	}
	return &app.FileTransferResult{
		Body: r, Size: r.Size(),
		OnFinish: func(_ context.Context, outcome app.FileTransferOutcome) { r.finished <- outcome },
	}, true, nil
}

func TestPDFPageAdmissionReleasedWithoutBody(t *testing.T) {
	b := app.New(nil, &catalog.Extension{})
	db := testdb.Open(t, b, app.Config{DevSeed: true, Origins: "http://localhost:5173"}, nil)
	e := &Extension{Storage: storage.NewAt(db.Config.StorageRoot)}
	if err := e.Seed(t.Context(), db.Owner); err != nil {
		t.Fatal(err)
	}
	api, err := b.Build(db.Config, db.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err := db.Owner.QueryRow(t.Context(), "SELECT id::text FROM core.resource_files").Scan(&id); err != nil {
		t.Fatal(err)
	}
	o, err := resolve(t.Context(), api.Queries(), lookup{id: id})
	if err != nil {
		t.Fatal(err)
	}
	// Use the published fixture for the real revocation check and supply the PDF via the hook.
	o.MimeType = "application/pdf"
	body := &pdfTransferBody{Reader: bytes.NewReader(testpdf.TwoPages("")), finished: make(chan app.FileTransferOutcome, 1)}
	api.RegisterFileTransferHook(body)
	policy := app.RoutePolicy{Auth: app.Public, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Exempt}
	app.Register(api, op("GET", "/render", "renderWithoutStream"), policy, func(ctx context.Context, in *PDFPageInput) (*out[bool], error) {
		resp, err := e.servePDFPage(ctx, api, "previewResourceFile", lookup{id: id}, o, *in)
		return reply(resp != nil, err)
	})
	w := httptest.NewRecorder()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	api.ServeHTTP(w, httptest.NewRequestWithContext(ctx, "GET", "/render?pdf_page=1", nil))
	if w.Code != 200 || !bytes.Equal(bytes.TrimSpace(w.Body.Bytes()), []byte("true")) {
		t.Fatal(w.Code, w.Body)
	}
	// A handler can exit before Huma invokes resp.Body.
	if !pdfSlot.TryLock() {
		t.Fatal("render slot retained by an unstarted response")
	}
	pdfSlot.Unlock()
	if body.closed != 1 {
		t.Fatalf("source closed %d times", body.closed)
	}
	cancel()
	select {
	case result := <-body.finished:
		if result != (app.FileTransferOutcome{Aborted: true, Status: 499}) {
			t.Fatal(result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("abandoned response did not finish the transfer")
	}
}

func TestPDFPageUsesOnlyTransformedBytes(t *testing.T) {
	// The original blob is deliberately unavailable. Never retry it if the
	// authorized transformation is invalid, too large or fails integrity.
	e := &Extension{}
	data := []byte("not a PDF")
	size := int64(len(data))
	for _, tc := range []struct {
		size int64
		want error
	}{
		{size, pdfpreview.ErrUnsupported},
		{size - 1, objectstore.ErrIntegrity},
		{size + 1, objectstore.ErrIntegrity},
		{pdfpreview.MaxSourceBytes + 1, pdfpreview.ErrTooLarge},
	} {
		res := &app.FileTransferResult{Body: &pdfTransferBody{Reader: bytes.NewReader(data)}, Size: tc.size}
		page, err := e.renderPDFPage(t.Context(), nil, object{}, res, 1)
		if !errors.Is(err, tc.want) || page.PNG != nil {
			t.Fatalf("size %d: %v", tc.size, err)
		}
	}
}

func TestPDFPageStreamAndFinish(t *testing.T) {
	data := testpdf.TwoPages("")
	for _, abort := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		body := &pdfTransferBody{Reader: bytes.NewReader(data)}
		var results []app.FileTransferOutcome
		res := &app.FileTransferResult{Body: body, Size: body.Size(), OnFinish: func(ctx context.Context, result app.FileTransferOutcome) {
			if ctx.Err() != nil || body.closed != 1 {
				t.Error("invalid finish lifecycle")
			}
			results = append(results, result)
		}}
		// No storage driver is available to reopen the untransformed blob.
		page, err := (&Extension{}).renderPDFPage(ctx, nil, object{}, res, 2)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if body.closed != 1 || res.Body != nil {
			cancel()
			t.Fatal("stream still owns the PDF source")
		}
		img := bytes.Clone(page.PNG)
		config, err := png.DecodeConfig(bytes.NewReader(img))
		if err != nil || config.Width != 2*config.Height {
			cancel()
			t.Fatal(config, err)
		}
		stream := streamPDFPage(ctx, 2, page, func(n int64, err error) { finish(ctx, res, n, err) })
		w := httptest.NewRecorder()
		op := streamOp("/", "previewResourceFile")
		c := humachi.NewContext(&op, httptest.NewRequestWithContext(ctx, "GET", "/", nil), w)
		if abort {
			cancel()
		}
		func() {
			defer func() {
				if v := recover(); (abort && v != http.ErrAbortHandler) || (!abort && v != nil) {
					t.Fatalf("unexpected stream panic: %v", v)
				}
			}()
			stream.Body(c)
		}()
		cancel()
		want := app.FileTransferOutcome{Completed: true, Status: 200, BytesWritten: int64(len(img))}
		if abort {
			want = app.FileTransferOutcome{Aborted: true, Status: 499}
		}
		if len(results) != 1 || results[0] != want || body.closed != 1 {
			t.Fatalf("outcome: %+v, want %+v, closes: %d", results, want, body.closed)
		}
		if abort {
			if w.Body.Len() != 0 {
				t.Fatal("canceled preview wrote bytes")
			}
			continue
		}
		h := w.Header()
		if w.Code != 200 || h.Get("Content-Type") != "image/png" || h.Get("Accept-Ranges") != "none" ||
			h.Get("Cache-Control") != "no-store" || h.Get(app.DeliveryHeader) != string(app.DeliveryMemoryOnly) ||
			h.Get(pdfPagesHeader) != "2" || h.Get("Content-Length") != strconv.Itoa(len(img)) || !bytes.Equal(w.Body.Bytes(), img) {
			t.Fatal(w.Code, h)
		}
	}
}
