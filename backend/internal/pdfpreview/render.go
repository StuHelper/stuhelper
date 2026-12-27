// Package pdfpreview rasterizes a single authorized PDF page in memory.
package pdfpreview

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

const (
	MaxSourceBytes = 50 << 20
	MaxPages       = 10000
	maxEdge        = 1600
	maxPNGBytes    = 8 << 20
	memoryPages    = (128 << 20) / (64 << 10)
	renderTimeout  = 8 * time.Second
)

var (
	ErrUnsupported = errors.New("cannot render PDF")
	ErrPage        = errors.New("invalid PDF page")
	ErrTooLarge    = errors.New("PDF preview exceeds limit")
)

type Page struct {
	PNG   []byte
	Pages int
}

func sandbox() webassembly.Config {
	return webassembly.Config{
		MaxTotal: 1,
		// A nil FSConfig would mount the host root in go-pdfium.
		FSConfig: wazero.NewFSConfig(),
		Stdout:   io.Discard,
		Stderr:   io.Discard,
		RuntimeConfig: wazero.NewRuntimeConfig().
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
			WithMemoryLimitPages(memoryPages).
			WithCloseOnContextDone(true),
	}
}

type engine struct {
	ready chan struct{}
	pool  pdfium.Pool
	err   error
}

// Lazily compile only the embedded code, once per process. A canceled first
// request can leave immediately. No document or request context is captured.
// Workers (including their linear memory) are destroyed on every Close.
var load = sync.OnceValue(func() *engine {
	e := &engine{ready: make(chan struct{})}
	go func() {
		// Compiler initialization runs outside the HTTP recovery middleware.
		// A host that disallows executable mappings must fail only previews.
		defer func() {
			if recover() != nil {
				e.err = errors.New("PDF renderer initialization failed")
			}
			close(e.ready)
		}()
		e.pool, e.err = webassembly.Init(sandbox())
	}()
	return e
})

func readyPool(ctx context.Context) (pdfium.Pool, error) {
	e := load()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-e.ready:
		return e.pool, e.err
	}
}

func worker(ctx context.Context, pool pdfium.Pool) (pdfium.Pdfium, func(), error) {
	instance, err := pool.GetInstanceWithContext(ctx)
	if err != nil {
		return nil, nil, err
	}
	// GetInstanceWithContext only cancels the wait. Kill cancels the actual
	// worker context, which wazero checks even during a long guest call.
	killed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(killed)
		_ = instance.Kill()
	})
	release := func() {
		if stop() {
			_ = instance.Close()
		} else {
			<-killed
		}
	}
	return instance, release, nil
}

// Render uses one-based page numbers. The caller admits the request before
// opening the source, so concurrent transfers cannot queue large PDF buffers.
func Render(ctx context.Context, data []byte, number int) (Page, error) {
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if number < 1 || number > MaxPages {
		return Page{}, ErrPage
	}
	if len(data) > MaxSourceBytes {
		return Page{}, ErrTooLarge
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return Page{}, ErrUnsupported
	}
	pool, err := readyPool(ctx)
	if err != nil {
		return Page{}, err
	}
	// Cold compilation consumes the outer transfer budget. Bound every
	// operation that handles untrusted data separately from that one-off cost.
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	page, err := render(ctx, pool, data, number)
	if ctx.Err() != nil {
		clear(page.PNG)
		return Page{}, ctx.Err()
	}
	return page, err
}

func render(ctx context.Context, pool pdfium.Pool, data []byte, number int) (Page, error) {
	instance, release, err := worker(ctx, pool)
	if err != nil {
		return Page{}, err
	}
	defer release()
	doc, err := instance.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return Page{}, ErrUnsupported
	}
	defer func() {
		// The worker may already have been killed by cancellation.
		_, _ = instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	}()
	count, err := instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil || count.PageCount < 1 {
		return Page{}, ErrUnsupported
	}
	if count.PageCount > MaxPages {
		return Page{}, ErrTooLarge
	}
	if number > count.PageCount {
		return Page{}, ErrPage
	}

	// Bound both dimensions before bitmap allocation. Include visible
	// annotations (e.g. a watermark) without enabling interactive forms.
	result, err := instance.RenderPageInPixels(&requests.RenderPageInPixels{
		Page:        requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: number - 1}},
		Width:       maxEdge,
		Height:      maxEdge,
		RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT | enums.FPDF_RENDER_FLAG_RENDER_LIMITEDIMAGECACHE,
	})
	if err != nil {
		return Page{}, ErrUnsupported
	}
	defer result.Cleanup()
	img := result.Result.RenderedImage
	if size := img.Bounds().Size(); size.X < 1 || size.Y < 1 || size.X > maxEdge || size.Y > maxEdge {
		return Page{}, ErrTooLarge
	}
	buf := pngBuffer{ctx: ctx}
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, img); err != nil {
		clear(buf.data.Bytes())
		return Page{}, err
	}
	return Page{PNG: buf.data.Bytes(), Pages: count.PageCount}, nil
}

type pngBuffer struct {
	ctx  context.Context
	data bytes.Buffer
}

func (b *pngBuffer) Write(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > maxPNGBytes-b.data.Len() {
		return 0, ErrTooLarge
	}
	return b.data.Write(p)
}
