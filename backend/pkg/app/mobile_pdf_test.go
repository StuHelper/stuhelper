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
	"sync"
	"sync/atomic"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/StuHelper/stuhelper/backend/internal/testpdf"
)

func pendingMobilePDF(t *testing.T) (admin, member client, sub resourceResult, gate *mockEligibilityExt, store *storage.Extension) {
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
	return admin, member, sub, gate, store
}

func TestMobilePDFPendingPage(t *testing.T) {
	admin, member, sub, gate, _ := pendingMobilePDF(t)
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
	hook := &stampTransferExt{}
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

func TestMobilePDFDownloadOnly(t *testing.T) {
	admin, member, sub, gate, _ := pendingMobilePDF(t)
	admin.do("POST", decisionPath(sub.Task), `{"action":"approve","expected_revision":1}`, 200)
	pair := decode[auth.TokenPair](t, member.do("POST", "auth/tokens", strings.Replace(localDevice, "native", "miniprogram", 1), 200))
	mp := mobileClient(t, member.api, pair)
	item := "resources/" + sub.Code
	detail := decode[struct {
		Version struct{ Files []struct{ ID string } }
	}](t, mp.do("GET", item, "", 200))
	if len(detail.Version.Files) != 1 {
		t.Fatal("expected one published document")
	}
	path := item + "/files/" + detail.Version.Files[0].ID
	member.do("GET", path+"/preview", "", 404)
	mp.do("GET", path+"/preview?pdf_page=2", "", 404)
	original := mp.do("GET", path+"/download", "", 200)
	if !bytes.Equal(original.Body.Bytes(), testpdf.TwoPages("")) || original.Header().Get(DeliveryHeader) != "explicit_export" ||
		!strings.HasPrefix(original.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("expected an explicit download of the original PDF")
	}
	gate.blocked["resources.download.restricted"] = []string{"membership"}
	mp.do("GET", path+"/download", "", 403)
}

// Hold the first read until both authenticated requests reach the PDF source.
type pdfOpenBarrier struct {
	storage.Driver
	opened atomic.Int32
	ready  chan struct{}
}

func (d *pdfOpenBarrier) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if d.opened.Add(1) == 2 {
		close(d.ready)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-d.ready:
		return d.Driver.Open(ctx, key)
	}
}

func TestMobilePDFConcurrentAdmins(t *testing.T) {
	admin, operator, sub, _, store := pendingMobilePDF(t)
	role := admin.createRole("resource_preview", "resources.moderate")
	admin.grant("member", role, `,"school":"east","campus":"main","module":"resources"`)
	detail := decode[ModerationTaskDetail](t, admin.do("GET", "admin/moderation/tasks/"+sub.Task, "", 200))
	queue := detail.Preview.Attachments[0].URL
	managed := strings.Replace(queue, "resources/", "resources/"+sub.ID+"/", 1)
	store.Driver = &pdfOpenBarrier{Driver: store.Driver, ready: make(chan struct{})}
	var wg sync.WaitGroup
	responses := []*httptest.ResponseRecorder{httptest.NewRecorder(), httptest.NewRecorder()}
	for i, tc := range []struct {
		viewer client
		path   string
	}{{admin, queue + "?pdf_page=1"}, {operator, managed + "?pdf_page=2"}} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
		for _, cookie := range tc.viewer.cookies {
			req.AddCookie(cookie)
		}
		wg.Go(func() { admin.api.ServeHTTP(responses[i], req) })
	}
	wg.Wait()
	for i, resp := range responses {
		if resp.Code != 200 || resp.Header().Get("X-StuHelper-PDF-Pages") != "2" {
			t.Errorf("preview %d: HTTP %d, %s", i, resp.Code, resp.Body)
			continue
		}
		cfg, err := imagepng.DecodeConfig(resp.Body)
		if err != nil || cfg.Width != (i+1)*cfg.Height {
			t.Errorf("preview %d returned the wrong page: %v, %v", i, cfg, err)
		}
	}
}
