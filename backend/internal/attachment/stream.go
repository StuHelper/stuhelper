package attachment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"syscall"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
)

type StreamResponse = huma.StreamResponse

func ImageOperation(path, id string) huma.Operation {
	content := map[string]*huma.MediaType{}
	for _, typ := range rasterTypes {
		content[typ] = &huma.MediaType{Schema: &huma.Schema{Type: "string", Format: "binary"}}
	}
	return huma.Operation{Method: "GET", Path: path, OperationID: id, Responses: map[string]*huma.Response{"200": {Description: "Raster image", Content: content}}}
}

type timedWriter struct {
	w http.ResponseWriter
	c *http.ResponseController
}

func (w timedWriter) Write(p []byte) (int, error) {
	_ = w.c.SetWriteDeadline(time.Now().Add(time.Minute))
	return w.w.Write(p)
}
func Stream(name, typ string, inline bool, start, n, total int64, partial bool, send func(io.Writer) error) *StreamResponse {
	return streamResponse(name, typ, inline, start, n, total, partial, true, send)
}

// StreamNoRange serves a full 200 response with Accept-Ranges: none for
// dynamically transformed representations whose bytes may vary per generation.
func StreamNoRange(name, typ string, inline bool, n int64, send func(io.Writer) error) *StreamResponse {
	return streamResponse(name, typ, inline, 0, n, n, false, false, send)
}

func streamResponse(name, typ string, inline bool, start, n, total int64, partial, acceptRanges bool, send func(io.Writer) error) *StreamResponse {
	return &StreamResponse{Body: func(c huma.Context) {
		_, w := humachi.Unwrap(c)
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Type", typ)
		disp := "attachment"
		if inline {
			disp = "inline"
			h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		}
		h.Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": name}))
		if n >= 0 {
			h.Set("Content-Length", strconv.FormatInt(n, 10))
			if acceptRanges {
				h.Set("Accept-Ranges", "bytes")
			} else {
				h.Set("Accept-Ranges", "none")
			}
		}
		if partial && acceptRanges {
			h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, start+n-1, total))
			w.WriteHeader(206)
		}
		if err := send(timedWriter{w, http.NewResponseController(w)}); err != nil {
			disconnected := errors.Is(c.Context().Err(), context.Canceled) &&
				(errors.Is(err, context.Canceled) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET))
			if !disconnected {
				app.LogFailure(c.Context(), c.Operation().OperationID, 500, err)
			} else {
				app.RecordStreamAbort(c.Context(), 499)
			}
			panic(http.ErrAbortHandler)
		}
	}}
}
