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
	"sync"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/testpdf"
	"github.com/klippa-app/go-pdfium/requests"
)

func TestColdPDFWaitCancellation(t *testing.T) {
	e := &engine{ready: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := e.readyPool(ctx)
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled request kept waiting for PDF compilation")
	}
	e.err = errors.New("initialization failed")
	close(e.ready)
	if _, err := e.readyPool(t.Context()); err != e.err {
		t.Fatalf("another waiter lost the initialization result: %v", err)
	}
	if _, err := e.readyPool(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("completed initialization masked cancellation: %v", err)
	}
}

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
		page, err := Render(t.Context(), bytes.NewReader(data), int64(len(data)), tc.number)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("page %d in %s, %d bytes", tc.number, time.Since(start), len(page.PNG))
		if page.Pages != 2 || len(page.PNG) > MaxPNGBytes {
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
		page, err := Render(t.Context(), bytes.NewReader(tc.data), int64(len(tc.data)), tc.number)
		if !errors.Is(err, tc.want) || len(page.PNG) != 0 || page.Pages != 0 {
			t.Fatalf("page %d: got %v, want %v", tc.number, err, tc.want)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Render(ctx, bytes.NewReader(data), int64(len(data)), 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type trackedPDF struct {
	*bytes.Reader
	read int
}

func (r *trackedPDF) Read(buf []byte) (int, error) {
	n, err := r.Reader.Read(buf)
	r.read += n
	return n, err
}

func TestRenderReadsPageOnDemand(t *testing.T) {
	// The second page's large uncompressed content stream is not needed.
	data := testpdf.TwoPages(strings.Repeat(" ", 2<<20))
	src := &trackedPDF{Reader: bytes.NewReader(data)}
	page, err := Render(t.Context(), src, src.Size(), 1)
	if err != nil || page.Pages != 2 || src.read <= 5 || src.read >= len(data) {
		t.Fatalf("read %d of %d bytes for page 1: %v", src.read, len(data), err)
	}
}

type cancelOnSeek struct {
	*bytes.Reader
	cancel context.CancelFunc
}

func (r cancelOnSeek) Seek(offset int64, whence int) (int64, error) {
	// The first seek comes from PDFium's custom document reader.
	r.cancel()
	return r.Reader.Seek(offset, whence)
}

func TestRenderCanceledDuringDocumentRead(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	data := testpdf.TwoPages("")
	src := cancelOnSeek{bytes.NewReader(data), cancel}
	if page, err := Render(ctx, src, src.Size(), 1); !errors.Is(err, context.Canceled) || len(page.PNG) != 0 {
		t.Fatalf("canceled render returned %d bytes, %v", len(page.PNG), err)
	}
	if page, err := Render(t.Context(), bytes.NewReader(data), src.Size(), 1); err != nil || page.Pages != 2 {
		t.Fatalf("render after cancellation failed: %v", err)
	}
}

func TestConcurrentPDFWorkers(t *testing.T) {
	pool, err := load().readyPool(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := worker(canceled, pool); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled worker checkout: %v", err)
	}
	// A second render must finish while the first worker is still checked out.
	_, release, err := worker(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	data := testpdf.TwoPages("")
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for _, pageNo := range []int{1, 2} {
		wg.Go(func() {
			page, err := Render(t.Context(), bytes.NewReader(data), int64(len(data)), pageNo)
			if err != nil || page.Pages != 2 || len(page.PNG) == 0 {
				errs <- errors.New("concurrent valid render failed")
			}
		})
	}
	wg.Go(func() {
		if _, err := Render(t.Context(), bytes.NewReader([]byte("%PDF-1.7\n%%EOF")), 14, 1); !errors.Is(err, ErrUnsupported) {
			errs <- errors.New("concurrent invalid render returned unexpected error")
		}
	})
	wg.Go(func() {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		if _, err := Render(ctx, cancelOnSeek{bytes.NewReader(data), stop}, int64(len(data)), 1); !errors.Is(err, context.Canceled) {
			errs <- errors.New("concurrent canceled render returned unexpected error")
		}
	})
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestPDFSandboxLimits(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cfg := sandbox()
	if cfg.FSConfig == nil || cfg.Stdout != io.Discard || cfg.Stderr != io.Discard || cfg.MaxTotal >= 0 || cfg.ReuseWorkers {
		t.Fatal("unexpected sandbox configuration")
	}
	pool, err := load().readyPool(ctx)
	if err != nil {
		t.Fatal(err)
	}
	instance, release, err := worker(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	var closeDoc func()
	defer func() { release(closeDoc) }()
	data := testpdf.TwoPages(strings.Repeat("0 0 200 100 re f\n", 5000))
	reader := bytes.NewReader(data)
	defer reader.Reset(nil)
	doc, err := instance.OpenDocument(&requests.OpenDocument{FileReader: reader, FileReaderSize: reader.Size()})
	if err != nil {
		t.Fatal(err)
	}
	closeDoc = func() {
		_, _ = instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	}
	// Ask the real WASM backend for a 144 MB bitmap. Its linear-memory
	// limit must stop allocation even independently of our pixel limit.
	req := requests.RenderPageInPixels{
		Page:  requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document}},
		Width: 6000, Height: 6000,
	}
	if out, err := instance.RenderPageInPixels(&req); err == nil {
		out.Cleanup()
		t.Fatal("allocated a bitmap beyond guest memory limit")
	} else if renderError(err) != ErrTooLarge {
		t.Fatalf("bitmap allocation failure misclassified: %v", err)
	}
	// Cancel a busy render after initialization, not just a wait for a worker.
	req.Page.ByIndex.Index = 1
	req.Width, req.Height = maxEdge, maxEdge
	start := time.Now()
	timer := time.AfterFunc(30*time.Millisecond, cancel)
	defer timer.Stop()
	if out, err := instance.RenderPageInPixels(&req); err == nil {
		if ctx.Err() == nil {
			out.Cleanup()
		}
		t.Fatal("render survived cancellation")
	}
	if ctx.Err() != context.Canceled || time.Since(start) > 2*time.Second {
		t.Fatalf("render did not stop promptly: %v after %s", ctx.Err(), time.Since(start))
	}
	t.Logf("active render stopped in %s", time.Since(start))
}
