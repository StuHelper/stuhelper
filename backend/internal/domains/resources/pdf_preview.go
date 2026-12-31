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
	// The HTTP write deadline starts before the handler. Allow for cold compilation.
	if in.controller != nil {
		_ = in.controller.SetWriteDeadline(time.Now().Add(pdfStartupTimeout + pdfTransferTimeout))
		defer func() { _ = in.controller.SetWriteDeadline(time.Now().Add(pdfTransferTimeout)) }()
	}
	ctx, cancel := context.WithTimeout(ctx, pdfStartupTimeout)
	defer cancel()
	return pdfpreview.Wait(ctx)
}

func (e *Extension) servePDFPage(ctx context.Context, a *app.API, opID string, i lookup, o object, in PDFPageInput) (*huma.StreamResponse, error) {
	if o.MimeType != "application/pdf" {
		return nil, pdfError(ctx, opID, pdfpreview.ErrUnsupported)
	}
	if o.SizeBytes > pdfpreview.MaxSourceBytes {
		return nil, pdfError(ctx, opID, pdfpreview.ErrTooLarge)
	}
	if err := in.waitForRenderer(ctx); err != nil {
		return nil, pdfError(ctx, opID, err)
	}
	renderCtx, cancel := context.WithTimeout(ctx, pdfTransferTimeout)
	defer cancel()
	src, err := e.Storage.OpenBlob(renderCtx, a.Pool(), o.BlobID)
	if errors.Is(err, objectstore.ErrNotFound) {
		return nil, app.NotFound()
	}
	if err != nil {
		return nil, pdfError(renderCtx, opID, err)
	}
	page, err := renderPDFPage(renderCtx, src, o.SizeBytes, in.PDFPage)
	if err != nil {
		return nil, pdfError(renderCtx, opID, err)
	}
	// Recheck the moderator's scope and the version after rendering.
	current, err := resolve(renderCtx, a.Queries(), i)
	if err != nil || current != o {
		clear(page.PNG)
		if err != nil {
			return nil, pdfError(renderCtx, opID, err)
		}
		return nil, app.NotFound()
	}
	return streamPDFPage(ctx, in.PDFPage, page), nil
}

func renderPDFPage(ctx context.Context, src io.ReadCloser, size int64, number int) (pdfpreview.Page, error) {
	closeSource := sync.OnceFunc(func() { _ = src.Close() })
	defer closeSource()
	// Closing the source unblocks a pending read on cancellation.
	stop := context.AfterFunc(ctx, closeSource)
	defer stop()
	if size > pdfpreview.MaxSourceBytes {
		return pdfpreview.Page{}, pdfpreview.ErrTooLarge
	}
	if size < 1 {
		return pdfpreview.Page{}, pdfpreview.ErrUnsupported
	}
	// Prefer random access for local files. Some streams only support rewind.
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

func streamPDFPage(ctx context.Context, number int, page pdfpreview.Page) *huma.StreamResponse {
	// Clear the page even if the request ends before the body starts.
	stop := context.AfterFunc(ctx, func() { clear(page.PNG) })
	return &huma.StreamResponse{Body: func(c huma.Context) {
		if !stop() {
			panic(http.ErrAbortHandler)
		}
		defer clear(page.PNG)
		c.SetHeader(pdfPagesHeader, strconv.Itoa(page.Pages))
		size := int64(len(page.PNG))
		attachment.StreamNoRange(fmt.Sprintf("page-%d.png", number), "image/png", true, size, func(w io.Writer) error {
			_, err := copyExact(w, transferReader{ctx, bytes.NewReader(page.PNG)}, size)
			return err
		}, app.DeliveryMemoryOnly).Body(c)
	}}
}
