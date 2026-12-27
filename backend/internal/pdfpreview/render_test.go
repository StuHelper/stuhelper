package pdfpreview

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/testpdf"
	"github.com/klippa-app/go-pdfium/requests"
)

func TestRenderPDFPages(t *testing.T) {
	data := testpdf.TwoPages("")
	for _, tc := range []struct {
		number, height int
		corner, center color.RGBA
	}{
		{1, maxEdge, color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}},
		{2, maxEdge / 2, color.RGBA{B: 255, A: 255}, color.RGBA{B: 255, A: 255}},
	} {
		start := time.Now()
		page, err := Render(t.Context(), data, tc.number)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("page %d in %s, %d bytes", tc.number, time.Since(start), len(page.PNG))
		if page.Pages != 2 || len(page.PNG) > maxPNGBytes {
			t.Fatal(page.Pages, len(page.PNG))
		}
		img, err := png.Decode(bytes.NewReader(page.PNG))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != image.Pt(maxEdge, tc.height) ||
			color.RGBAModel.Convert(img.At(20, 20)) != tc.corner ||
			color.RGBAModel.Convert(img.At(maxEdge/2, tc.height/2)) != tc.center {
			t.Fatalf("unexpected image for page %d: %v %v %v", tc.number, img.Bounds(), img.At(20, 20), img.At(maxEdge/2, tc.height/2))
		}
	}
}

func TestRenderRejectsInvalidPDFAndPage(t *testing.T) {
	data := testpdf.TwoPages("")
	for _, tc := range []struct {
		data   []byte
		number int
		want   error
	}{
		{[]byte("not a PDF"), 1, ErrUnsupported},
		{[]byte("%PDF-1.7\n%%EOF"), 1, ErrUnsupported},
		{data, 0, ErrPage}, {data, 3, ErrPage}, {data, MaxPages + 1, ErrPage},
	} {
		page, err := Render(t.Context(), tc.data, tc.number)
		if !errors.Is(err, tc.want) || len(page.PNG) != 0 || page.Pages != 0 {
			t.Fatalf("page %d: got %v, want %v", tc.number, err, tc.want)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Render(ctx, data, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestPDFSandboxLimits(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cfg := sandbox()
	if cfg.FSConfig == nil || cfg.Stdout != io.Discard || cfg.Stderr != io.Discard || cfg.MaxTotal != 1 || cfg.ReuseWorkers {
		t.Fatal("unexpected sandbox configuration")
	}
	pool, err := readyPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	instance, release, err := worker(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	data := testpdf.TwoPages(strings.Repeat("0 0 200 100 re f\n", 5000))
	doc, err := instance.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		// The worker may already have been killed by cancellation.
		_, _ = instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	}()
	// Ask the real WASM backend for a 144 MB bitmap. Its linear-memory
	// limit must stop allocation even independently of our pixel limit.
	req := requests.RenderPageInPixels{
		Page:  requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document}},
		Width: 6000, Height: 6000,
	}
	if out, err := instance.RenderPageInPixels(&req); err == nil {
		out.Cleanup()
		t.Fatal("allocated a bitmap beyond guest memory limit")
	}
	// Cancel a busy render after initialization, not just a wait for a worker.
	req.Page.ByIndex.Index = 1
	req.Width, req.Height = maxEdge, maxEdge
	start := time.Now()
	timer := time.AfterFunc(30*time.Millisecond, cancel)
	defer timer.Stop()
	if out, err := instance.RenderPageInPixels(&req); err == nil {
		out.Cleanup()
		t.Fatal("render survived cancellation")
	}
	if ctx.Err() != context.Canceled || time.Since(start) > 2*time.Second {
		t.Fatalf("render did not stop promptly: %v after %s", ctx.Err(), time.Since(start))
	}
	t.Logf("active render stopped in %s", time.Since(start))
}
