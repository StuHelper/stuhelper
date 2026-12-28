package app

import (
	"bytes"
	"context"
	"image/color"
	imagepng "image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/testpdf"
)

func pendingMobilePDF(t *testing.T) (admin, member client, sub resourceResult, gate *mockEligibilityExt) {
	t.Helper()
	db, store := wp02DB(t, true)
	gate = &mockEligibilityExt{cap: "test.eligibility", blocked: map[string][]string{}}
	_, admin, member = buildStorageTestAPI(t, db, store, gate)
	source := testpdf.TwoPages("")
	upload := uploadResourceAsset(t, member, "lecture.pdf", source)
	body := wp02Body(t, db, upload.Asset, "restricted", "unknown")
	draft := decode[resourceResult](t, member.do("POST", resourceList, body, 200))
	sub = decode[resourceResult](t, member.do("POST", "resources/"+draft.ID+"/submit", rev1, 200))
	if sub.State != "pending" || sub.Task == "" {
		t.Fatal("expected a pending document with a moderation task", sub)
	}
	return admin, member, sub, gate
}

func mobilePDF(t *testing.T) (member, mp client, path string, gate *mockEligibilityExt) {
	t.Helper()
	admin, member, sub, gate := pendingMobilePDF(t)
	admin.do("POST", decisionPath(sub.Task), `{"action":"approve","expected_revision":1}`, 200)
	pair := decode[auth.TokenPair](t, member.do("POST", "auth/tokens", strings.Replace(localDevice, "native", "miniprogram", 1), 200))
	mp = mobileClient(t, member.api, pair)
	item := "resources/" + sub.Code
	detail := decode[struct {
		Version struct{ Files []struct{ ID string } }
	}](t, mp.do("GET", item, "", 200))
	if len(detail.Version.Files) != 1 {
		t.Fatal("expected one published document")
	}
	path = item + "/files/" + detail.Version.Files[0].ID + "/preview?school=east"
	return member, mp, path, gate
}

func TestMobilePendingPDFPage(t *testing.T) {
	admin, member, sub, gate := pendingMobilePDF(t)
	pair := decode[auth.TokenPair](t, admin.do("POST", "auth/tokens", `{"username":"admin","password":"demo-admin","client_kind":"miniprogram"}`, 200))
	mp := mobileClient(t, admin.api, pair)
	detail := decode[ModerationTaskDetail](t, mp.do("GET", "admin/moderation/tasks/"+sub.Task, "", 200))
	if len(detail.Preview.Attachments) != 1 || detail.Preview.Attachments[0].MIME != "application/pdf" {
		t.Fatal("expected one PDF in the moderation queue", detail.Preview.Attachments)
	}
	path := strings.TrimPrefix(detail.Preview.Attachments[0].URL, "/api/v1/")
	if !strings.HasPrefix(path, "admin/resources/versions/") {
		t.Fatal(path)
	}
	// Neither version-specific preview should depend on publication or member access.
	gate.blocked["resources.download.restricted"] = []string{"membership"}
	hook := &pdfPageHook{}
	admin.api.RegisterFileTransferHook(hook)
	for _, url := range []string{path, strings.Replace(path, "resources/", "resources/"+sub.ID+"/", 1)} {
		page := mp.do("GET", url+"?pdf_page=1", "", 200)
		h := page.Header()
		if h.Get("Content-Type") != "image/png" || h.Get("X-StuHelper-PDF-Pages") != "2" ||
			h.Get("Cache-Control") != "no-store" || h.Get("X-StuHelper-Delivery-Purpose") != "memory_only" ||
			h.Get("Accept-Ranges") != "none" {
			t.Fatalf("%s: unexpected page headers: %v", url, h)
		}
		img, err := imagepng.Decode(page.Body)
		if err != nil {
			t.Fatal(err)
		}
		size := img.Bounds().Size()
		if size.X != size.Y || color.RGBAModel.Convert(img.At(20, 20)) != (color.RGBA{R: 255, A: 255}) ||
			color.RGBAModel.Convert(img.At(size.X/2, size.Y/2)) != (color.RGBA{G: 255, A: 255}) {
			t.Fatalf("%s: expected a red square with a green stamp", url)
		}
		member.do("GET", url+"?pdf_page=1", "", 403)
		mp.do("GET", url+"?pdf_page=3", "", 422)
		mp.do("GET", url+"?pdf_page=", "", 422)
		mp.do("GET", url+"?pdf_page=1&pdf_page=2", "", 422)
		mp.headers["Range"] = "bytes=0-3"
		mp.do("GET", url+"?pdf_page=1", "", 422)
		if got := mp.do("GET", url, "", 206); got.Body.String() != "%PDF" {
			t.Fatal("expected the original PDF byte range")
		}
		delete(mp.headers, "Range")
	}
	if len(hook.inputs) != 0 || len(hook.outcomes) != 0 {
		t.Fatal("moderator previews invoked the member transfer hook")
	}
}

func TestMobilePublishedPDFPage(t *testing.T) {
	member, mp, path, gate := mobilePDF(t)
	original := member.do("GET", path, "", 200)
	if !bytes.Equal(original.Body.Bytes(), testpdf.TwoPages("")) {
		t.Fatal("unpaged readers must receive the original PDF")
	}
	page := mp.do("GET", path+"&pdf_page=2", "", 200)
	if page.Header().Get("Content-Type") != "image/png" || page.Header().Get("X-StuHelper-PDF-Pages") != "2" ||
		page.Header().Get("Cache-Control") != "no-store" || page.Header().Get("X-StuHelper-Delivery-Purpose") != "memory_only" {
		t.Fatalf("unexpected page headers: %v", page.Header())
	}
	decoded, err := imagepng.Decode(page.Body)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != 2*decoded.Bounds().Dy() {
		t.Fatal("expected the second landscape page")
	}
	mp.do("GET", path+"&pdf_page=3", "", 422)
	gate.blocked["resources.download.restricted"] = []string{"membership"}
	mp.do("GET", path+"&pdf_page=1", "", 403)
}

type slowPDFWriter struct {
	*httptest.ResponseRecorder
	started, resume chan struct{}
}

func (w *slowPDFWriter) Write(p []byte) (int, error) {
	if w.Body.Len() == 0 {
		close(w.started)
		<-w.resume
	}
	return w.ResponseRecorder.Write(p)
}

func TestMobilePDFPageSlowReader(t *testing.T) {
	member, mp, path, _ := mobilePDF(t)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/"+path+"&pdf_page=1", nil)
	for _, cookie := range member.cookies {
		req.AddCookie(cookie)
	}
	w := &slowPDFWriter{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		member.api.ServeHTTP(w, req)
	}()
	defer func() {
		close(w.resume)
		<-done
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Error("first preview failed", w.Code)
		}
	}()
	select {
	case <-w.started:
	case <-done:
		t.Fatal("first request ended without streaming")
	case <-time.After(35 * time.Second):
		t.Fatal("first preview never started")
	}
	if w.Header().Get("Content-Type") != "image/png" {
		t.Fatal(w.Header())
	}
	second := mp.do("GET", path+"&pdf_page=2", "", 200)
	if _, err := imagepng.Decode(second.Body); err != nil {
		t.Fatal(err)
	}
}

type pdfPageHook struct {
	inputs   []FileTransferInput
	outcomes []FileTransferOutcome
	stamp    func(context.Context, []byte) ([]byte, error)
}

func (h *pdfPageHook) TransformFile(_ context.Context, in FileTransferInput, _ func() (io.ReadCloser, error)) (*FileTransferResult, bool, error) {
	h.inputs = append(h.inputs, in)
	if in.PDFPage == 0 {
		return nil, false, nil
	}
	return &FileTransferResult{
		TransformPage: h.stamp,
		OnFinish: func(_ context.Context, result FileTransferOutcome) {
			h.outcomes = append(h.outcomes, result)
		},
	}, true, nil
}

func TestMobilePDFPageTransform(t *testing.T) {
	member, mp, path, _ := mobilePDF(t)
	stamp := testPNGBytes(t, 16, 8, color.RGBA{G: 255, A: 255})
	h := &pdfPageHook{stamp: func(ctx context.Context, png []byte) ([]byte, error) {
		cfg, err := imagepng.DecodeConfig(bytes.NewReader(png))
		if err != nil || cfg.Width != 2*cfg.Height || ctx.Err() != nil {
			t.Fatal("expected rendered page two", cfg, err, ctx.Err())
		}
		return bytes.Clone(stamp), nil
	}}
	member.api.RegisterFileTransferHook(h)
	member.do("GET", path, "", 200)
	page := mp.do("GET", path+"&pdf_page=2", "", 200)
	if !bytes.Equal(page.Body.Bytes(), stamp) || page.Header().Get("X-StuHelper-PDF-Pages") != "2" {
		t.Fatal("lost transformed PNG or original page count")
	}
	if len(h.inputs) != 2 || h.inputs[0].PDFPage != 0 || h.inputs[1].PDFPage != 2 ||
		!h.inputs[1].Inline || h.inputs[1].MimeType != "application/pdf" || h.inputs[1].DeliveryPurpose != DeliveryMemoryOnly {
		t.Fatal("unexpected transfer input")
	}
	h.stamp = func(context.Context, []byte) ([]byte, error) { return nil, appcore.Forbidden() }
	mp.do("GET", path+"&pdf_page=1", "", 403)
	mp.do("GET", path+"&pdf_page=3", "", 422)
	if len(h.outcomes) != 3 ||
		h.outcomes[0] != (FileTransferOutcome{Completed: true, Status: 200, BytesWritten: int64(len(stamp))}) ||
		h.outcomes[1] != (FileTransferOutcome{Status: 403}) || h.outcomes[2] != (FileTransferOutcome{Status: 422}) {
		t.Fatal(h.outcomes)
	}
}
