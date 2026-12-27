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

func (e *Extension) servePDFPage(ctx context.Context, a *app.API, o object, number int) (response *huma.StreamResponse, err error) {
	if o.MimeType != "application/pdf" {
		return nil, pdfError(ctx, pdfpreview.ErrUnsupported)
	}
	if o.SizeBytes > pdfpreview.MaxSourceBytes {
		return nil, pdfError(ctx, pdfpreview.ErrTooLarge)
	}
	if !pdfSlot.TryLock() {
		return nil, huma.ErrorWithHeaders(app.NewError(429, "rate_limited", "PDF preview busy"), http.Header{"Retry-After": {"1"}})
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	var res *app.FileTransferResult
	complete := func(n int64, cause error) {
		defer pdfSlot.Unlock()
		defer cancel()
		finish(ctx, res, n, cause)
	}
	defer func() {
		if response == nil {
			if err == nil {
				err = http.ErrAbortHandler
			}
			err = pdfError(ctx, err)
			complete(0, err)
		}
	}()

	res, err = e.prepareMember(ctx, cancel, a, o, true)
	if err != nil {
		return nil, err
	}
	page, err := e.renderPDFPage(ctx, a, o, res, number)
	if err != nil {
		return nil, err
	}
	// The published version may have changed during the read or render.
	if err = checkTransferFile(ctx, a.Queries(), o); err != nil {
		clear(page.PNG)
		return nil, err
	}
	return streamPDFPage(ctx, number, page, complete), nil
}

func (e *Extension) renderPDFPage(ctx context.Context, a *app.API, o object, res *app.FileTransferResult, number int) (pdfpreview.Page, error) {
	var src io.Reader
	size := o.SizeBytes
	if res != nil {
		src, size = res.Body, res.Size
	} else {
		f, err := e.Storage.OpenBlob(ctx, a.Pool(), o.BlobID)
		if err != nil {
			if errors.Is(err, objectstore.ErrNotFound) {
				err = app.NotFound()
			}
			return pdfpreview.Page{}, err
		}
		defer func() { _ = f.Close() }()
		src = f
	}
	if size > pdfpreview.MaxSourceBytes {
		return pdfpreview.Page{}, pdfpreview.ErrTooLarge
	}
	if size < 1 {
		return pdfpreview.Page{}, pdfpreview.ErrUnsupported
	}
	// Read through EOF to catch a size mismatch or a final integrity error.
	data := bytes.NewBuffer(make([]byte, 0, size+1+bytes.MinRead))
	defer func() { clear(data.Bytes()) }()
	n, err := data.ReadFrom(io.LimitReader(transferReader{ctx, src}, size+1))
	if err != nil {
		return pdfpreview.Page{}, err
	}
	if n != size {
		return pdfpreview.Page{}, objectstore.ErrIntegrity
	}
	return pdfpreview.Render(ctx, data.Bytes(), number)
}

func pdfError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return app.TransientError(ctx, "previewResourceFile", err)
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
	return &huma.StreamResponse{Body: func(c huma.Context) {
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
