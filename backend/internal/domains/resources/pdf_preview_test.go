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

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/StuHelper/stuhelper/backend/internal/pdfpreview"
	"github.com/StuHelper/stuhelper/backend/internal/testpdf"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
)

func TestPDFPageQuery(t *testing.T) {
	// Exercise Huma's parameter binding and Resolve together, without storage.
	a := app.NewAPI(app.Config{})
	policy := app.RoutePolicy{Auth: app.Public, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Exempt}
	app.Register(a, op("GET", "/parse/{version_id}/{file_id}", "parsePDFPage"), policy, func(ctx context.Context, in *AdminFile) (*out[int], error) {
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
		r := httptest.NewRequest("GET", "/parse/00000000-0000-4000-8000-000000000002/00000000-0000-4000-8000-000000000001?"+tc.query, nil)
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
	for _, id := range []string{"downloadResourceFile", "previewAdminResourceFile", "previewManagedResourceFile", "downloadResourcePackage"} {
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

func TestPDFPageSourceLimits(t *testing.T) {
	e := &Extension{}
	o := object{}
	for _, tc := range []struct {
		mime string
		size int64
		want int
	}{
		{"text/plain", 10, 415},
		{"application/pdf", pdfpreview.MaxSourceBytes + 1, 413},
	} {
		o.MimeType, o.SizeBytes = tc.mime, tc.size
		resp, err := e.servePDFPage(t.Context(), nil, "previewAdminResourceFile", lookup{}, o, PDFPageInput{PDFPage: 1})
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
	resp, err := (&Extension{}).servePDFPage(ctx, nil, "previewAdminResourceFile", lookup{}, o, PDFPageInput{PDFPage: 1})
	if resp != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled request reached the transfer: %v", err)
	}
}

func TestPDFPageSourceIntegrity(t *testing.T) {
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
		page, err := renderPDFPage(t.Context(), io.NopCloser(bytes.NewReader(data)), tc.size, 1)
		if !errors.Is(err, tc.want) || page.PNG != nil {
			t.Fatalf("size %d: %v", tc.size, err)
		}
	}
}

func TestPDFPageStream(t *testing.T) {
	data := testpdf.TwoPages("")
	for _, abort := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		src := io.NopCloser(bytes.NewReader(data))
		page, err := renderPDFPage(ctx, src, int64(len(data)), 2)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		img := bytes.Clone(page.PNG)
		config, err := png.DecodeConfig(bytes.NewReader(img))
		if err != nil || config.Width != 2*config.Height {
			cancel()
			t.Fatal(config, err)
		}
		stream := streamPDFPage(ctx, 2, page)
		w := httptest.NewRecorder()
		op := streamOp("/", "previewAdminResourceFile")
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
		if abort {
			if w.Body.Len() != 0 {
				t.Fatal("canceled preview wrote bytes")
			}
			continue
		}
		if !bytes.Equal(page.PNG, make([]byte, len(img))) {
			t.Fatal("stream retained rendered data")
		}
		h := w.Header()
		if w.Code != 200 || h.Get("Content-Type") != "image/png" || h.Get("Accept-Ranges") != "none" ||
			h.Get("Cache-Control") != "no-store" || h.Get(app.DeliveryHeader) != string(app.DeliveryMemoryOnly) ||
			h.Get(pdfPagesHeader) != "2" || h.Get("Content-Length") != strconv.Itoa(len(img)) || !bytes.Equal(w.Body.Bytes(), img) {
			t.Fatal(w.Code, h)
		}
	}
}
