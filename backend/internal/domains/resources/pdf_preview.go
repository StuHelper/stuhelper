package resources

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/StuHelper/stuhelper/backend/internal/pdfpreview"
	"github.com/danielgtaylor/huma/v2"
)

// Admit a single transfer before transformation and buffering. A queue of
// requests holding transformed PDFs would defeat the per-render memory cap.
var pdfSlot sync.Mutex

const (
	pdfStartupTimeout  = 2 * time.Minute
	pdfTransferTimeout = 30 * time.Second
)

func (in PDFPageInput) waitForRenderer(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pdfpreview.Warm() {
		return pdfpreview.Wait(ctx)
	}
	// The server's write deadline also starts before the handler. Only the
	// admitted cold request needs a separate window for trusted startup.
	if in.controller != nil {
		_ = in.controller.SetWriteDeadline(time.Now().Add(pdfStartupTimeout + pdfTransferTimeout))
		defer func() { _ = in.controller.SetWriteDeadline(time.Now().Add(pdfTransferTimeout)) }()
	}
	ctx, cancel := context.WithTimeout(ctx, pdfStartupTimeout)
	defer cancel()
	return pdfpreview.Wait(ctx)
}

func (e *Extension) servePDFPage(ctx context.Context, a *app.API, opID string, i lookup, o object, in PDFPageInput) (response *huma.StreamResponse, err error) {
	if o.MimeType != "application/pdf" {
		return nil, pdfError(ctx, opID, pdfpreview.ErrUnsupported)
	}
	if o.SizeBytes > pdfpreview.MaxSourceBytes {
		return nil, pdfError(ctx, opID, pdfpreview.ErrTooLarge)
	}
	if !pdfSlot.TryLock() {
		return nil, huma.ErrorWithHeaders(app.NewError(429, "rate_limited", "PDF preview busy"), http.Header{"Retry-After": {"1"}})
	}
	// Bound rendering, never a client's writes or the lifetime of a response.
	unlock := sync.OnceFunc(pdfSlot.Unlock)
	defer unlock()
	if err := in.waitForRenderer(ctx); err != nil {
		return nil, pdfError(ctx, opID, err)
	}
	number := in.PDFPage
	ctx, cancel := context.WithTimeout(ctx, pdfTransferTimeout)
	var res *app.FileTransferResult
	complete := func(n int64, cause error) {
		defer cancel()
		finish(ctx, res, n, cause)
	}
	defer func() {
		if response == nil {
			if err == nil {
				err = http.ErrAbortHandler
			}
			err = pdfError(ctx, opID, err)
			unlock()
			complete(0, err)
		}
	}()

	if i.version == "" {
		res, err = e.prepareMember(ctx, cancel, a, o, app.FileTransferInput{Inline: true, PDFPage: number})
		if err != nil {
			return nil, err
		}
	}
	page, err := e.renderPDFPage(ctx, a, o, res, number)
	if err != nil {
		return nil, err
	}
	if res != nil && res.TransformPage != nil {
		page.PNG, err = res.TransformPage(ctx, page.PNG)
		if err != nil {
			return nil, err
		}
		if err = pdfpreview.CheckPNG(page.PNG); err != nil {
			clear(page.PNG)
			return nil, err
		}
	}
	// Recheck the same grant and source after rendering. Moderators can
	// preview pending versions, which are never in the published manifest.
	if i.version == "" {
		err = checkTransferFile(ctx, a.Queries(), o)
	} else {
		var current object
		current, err = resolve(ctx, a.Queries(), i)
		if err == nil && current != o {
			err = app.NotFound()
		}
	}
	if err != nil {
		clear(page.PNG)
		return nil, err
	}
	return streamPDFPage(ctx, number, page, complete), nil
}

func (e *Extension) renderPDFPage(ctx context.Context, a *app.API, o object, res *app.FileTransferResult, number int) (pdfpreview.Page, error) {
	var src io.ReadCloser
	size := o.SizeBytes
	if res != nil && res.Body != nil {
		src, size = res.Body, res.Size
		res.Body = nil // The renderer owns the source, finish only needs the outcome.
	} else {
		f, err := e.Storage.OpenBlob(ctx, a.Pool(), o.BlobID)
		if err != nil {
			if errors.Is(err, objectstore.ErrNotFound) {
				err = app.NotFound()
			}
			return pdfpreview.Page{}, err
		}
		src = f
	}
	closeSource := sync.OnceFunc(func() { _ = src.Close() })
	defer closeSource()
	if size > pdfpreview.MaxSourceBytes {
		return pdfpreview.Page{}, pdfpreview.ErrTooLarge
	}
	if size < 1 {
		return pdfpreview.Page{}, pdfpreview.ErrUnsupported
	}
	// Local files and transformed buffers support random access. A streaming
	// wrapper may implement Seek only for an initial rewind.
	if seeker, ok := src.(io.ReadSeeker); ok {
		end, seekErr := seeker.Seek(0, io.SeekEnd)
		if _, err := seeker.Seek(0, io.SeekStart); err != nil {
			return pdfpreview.Page{}, err
		}
		if seekErr == nil {
			if end != size {
				return pdfpreview.Page{}, objectstore.ErrIntegrity
			}
			return pdfpreview.Render(ctx, seeker, size, number)
		}
	}
	// Read sequential streams through EOF to catch final integrity errors.
	data := bytes.NewBuffer(make([]byte, 0, size+1+bytes.MinRead))
	defer func() { clear(data.Bytes()) }()
	n, err := data.ReadFrom(io.LimitReader(transferReader{ctx, src}, size+1))
	closeSource()
	if err != nil {
		return pdfpreview.Page{}, err
	}
	if n != size {
		return pdfpreview.Page{}, objectstore.ErrIntegrity
	}
	return pdfpreview.Render(ctx, bytes.NewReader(data.Bytes()), size, number)
}

func pdfError(ctx context.Context, opID string, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return app.TransientError(ctx, opID, err)
	case errors.Is(err, pdfpreview.ErrUnsupported):
		return app.NewError(415, "unsupported_media_type", "PDF preview unavailable")
	case errors.Is(err, pdfpreview.ErrPage):
		return app.Invalid()
	case errors.Is(err, pdfpreview.ErrTooLarge):
		return app.NewError(413, "payload_too_large", "PDF preview exceeds limit")
	default:
		return err
	}
}

func streamPDFPage(ctx context.Context, number int, page pdfpreview.Page, complete func(int64, error)) *huma.StreamResponse {
	// If the handler exits without starting the body, request cancellation
	// still releases the hook reservation and the rendered bytes.
	abandon := sync.OnceFunc(func() {
		clear(page.PNG)
		complete(0, ctx.Err())
	})
	stop := context.AfterFunc(ctx, abandon)
	return &huma.StreamResponse{Body: func(c huma.Context) {
		if !stop() {
			abandon()
			panic(http.ErrAbortHandler)
		}
		var written int64
		err := http.ErrAbortHandler
		defer func() {
			clear(page.PNG)
			complete(written, err)
		}()
		c.SetHeader(pdfPagesHeader, strconv.Itoa(page.Pages))
		size := int64(len(page.PNG))
		attachment.StreamNoRange(fmt.Sprintf("page-%d.png", number), "image/png", true, size, func(w io.Writer) error {
			written, err = io.CopyN(w, transferReader{ctx, bytes.NewReader(page.PNG)}, size)
			return err
		}, app.DeliveryMemoryOnly).Body(c)
	}}
}
