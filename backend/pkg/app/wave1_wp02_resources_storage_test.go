package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
)

func wp02DB(t *testing.T, encrypted bool) (testdb.Fixture, *storage.Extension) {
	t.Helper()
	key := ""
	if encrypted {
		key = r5aKeyV1
	}
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEY", key)
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEYS_PREV", "")
	t.Setenv("STUHELPER_STORAGE_RESTRICTED_PURPOSES", "resource_file")
	t.Setenv("STUHELPER_STORAGE_MANAGED_REPLICAS", "1")
	db := testdb.Open(t, New(), Config{DevSeed: true, Origins: localOrigin, LocalAuth: true, CursorKey: strings.Repeat("a", 32)}, &seeded)
	return db, storage.NewAt(db.Config.StorageRoot)
}

func wp02Body(t *testing.T, db testdb.Fixture, asset, access, origin string) string {
	t.Helper()
	var cat, course string
	if err := db.Runtime.QueryRow(t.Context(), `SELECT k.id::text,c.id::text FROM core.schools s
	JOIN core.resource_categories k ON s.id=k.school_id AND k.slug='slides'
	JOIN core.courses c ON s.id=c.school_id AND c.course_code='MATH101' WHERE s.slug='east'`).Scan(&cat, &course); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`{"title":"Notes","origin_kind":%q,"access":%q,"category_id":%q,"course_id":%q,"media_asset_ids":[%q]}`, origin, access, cat, course, asset)
}

func wp02Problem(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if got := w.Result().Header.Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
		t.Fatalf("response content type %s", got)
	}
	if p := decode[Problem](t, w); p.Status != status || p.Code != code || w.Code != status {
		t.Fatal(p)
	}
}

func TestWave1WP02AccessAndLicense(t *testing.T) {
	db, store := wp02DB(t, false)
	_, admin, m := buildStorageTestAPI(t, db, store)
	f := reviewFixture{root: admin, member: m, owner: db.Owner}
	if err := New().VerifyCatalogGrants(t.Context(), db.Runtime, db.Config.RuntimeRole); err != nil {
		t.Fatal(err)
	}
	f.count(1, "SELECT count(*) FROM platform.legal_documents WHERE slug='upload-license' AND NOT requires_consent")
	f.count(0, "SELECT count(*) FROM platform.legal_document_versions WHERE slug='upload-license'")
	asset := uploadResourceAsset(t, m, "public.txt", []byte("public notes"))
	original := wp02Body(t, db, asset.Asset, "public", "original")
	m.do("POST", resourceList, original, 503)
	digest := publishLegalVersion(t, admin, "upload-license", "one", false)
	meta := decode[struct {
		License struct {
			Version, Digest, Path string
			Effective             string `json:"effective_date"`
		} `json:"upload_license"`
	}](t, m.do("GET", resourceList+"/meta", "", 200))
	if meta.License.Digest != digest || meta.License.Version != "one" || meta.License.Effective != "2026-02-01" || meta.License.Path != "/api/v1/legal/documents/upload-license/versions/one" {
		t.Fatal(meta)
	}
	m.do("GET", strings.TrimPrefix(meta.License.Path, "/api/v1/"), "", 200)
	confirm := func(v, d string) string {
		return strings.Replace(original, "{", fmt.Sprintf(`{"upload_license_version":%q,"upload_license_digest":%q,`, v, d), 1)
	}
	m.do("POST", resourceList, original, 409)
	m.do("POST", resourceList, confirm("one", strings.Repeat("0", 64)), 409)
	m.do("POST", resourceList, strings.Replace(confirm("one", digest), `"public"`, `"restricted"`, 1), 422)
	r := decode[resourceResult](t, m.do("POST", resourceList, confirm("one", digest), 200))
	f.count(1, `SELECT count(*) FROM core.resource_versions WHERE resource_id=$1 AND access='public'
	    AND upload_license_version='one' AND upload_license_digest=$2 AND upload_license_confirmed_at IS NOT NULL`, r.ID, digest)
	path := "resources/" + r.ID
	digest = publishLegalVersion(t, admin, "upload-license", "two", false)
	m.do("POST", path+"/submit", rev1, 409)
	edit := strings.Replace(confirm("two", digest), "{", `{"expected_revision":1,`, 1)
	m.do("PUT", path, strings.Replace(edit, `"public"`, `"restricted"`, 1), 422)
	m.do("PUT", path, edit, 200)
	sub := decode[resourceResult](t, m.do("POST", path+"/submit", `{"expected_revision":2}`, 200))
	f.exec("UPDATE core.resource_versions SET access='restricted' WHERE resource_id=$1", r.ID)
	admin.do("POST", decisionPath(sub.Task), `{"action":"approve","expected_revision":1}`, 422)
	f.exec("UPDATE core.resource_versions SET access='public' WHERE resource_id=$1", r.ID)
	publishLegalVersion(t, admin, "upload-license", "three", false)
	admin.do("POST", decisionPath(sub.Task), `{"action":"approve","expected_revision":1}`, 409)
	f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND state='pending' AND active_version_id IS NULL", r.ID)
}

func TestWave1WP02RestoreOriginalAfterLicenseChange(t *testing.T) {
	db, store := wp02DB(t, false)
	_, admin, m := buildStorageTestAPI(t, db, store)
	f := reviewFixture{root: admin, member: m, owner: db.Owner}
	digest := publishLegalVersion(t, admin, "upload-license", "v1", false)
	draft := func(name string) resourceResult {
		t.Helper()
		asset := uploadResourceAsset(t, m, name+".txt", []byte(name))
		body := wp02Body(t, db, asset.Asset, "public", "original")
		body = strings.Replace(body, "{", fmt.Sprintf(`{"upload_license_version":"v1","upload_license_digest":%q,`, digest), 1)
		return decode[resourceResult](t, m.do("POST", resourceList, body, 200))
	}
	r := draft("published")
	path := "resources/" + r.ID
	sub := decode[resourceResult](t, m.do("POST", path+"/submit", rev1, 200))
	f.decision(sub.Task, "approve")
	stale := draft("draft")
	publishLegalVersion(t, admin, "upload-license", "v2", false)
	m.do("POST", "resources/"+stale.ID+"/submit", rev1, 409)
	moderate := func(rev int, action string, status int) {
		t.Helper()
		admin.do("POST", "admin/"+path+"/moderate", fmt.Sprintf(`{"expected_revision":%d,"action":%q}`, rev, action), status)
	}
	moderate(3, "hide", 200)
	moderate(4, "restore", 200)
	m.do("GET", "resources/"+r.Code, "", 200)
	moderate(5, "remove", 200)
	appeal := decode[resourceResult](t, m.do("POST", path+"/requests", `{"kind":"appeal","reason":"please review"}`, 200))
	f.appealReviewer().decideAppeal(appeal.Task, "approve")
	f.count(1, `SELECT count(*) FROM core.resources r JOIN core.resource_versions v ON v.id=r.active_version_id
		WHERE r.id=$1 AND r.state='published' AND v.upload_license_version='v1'
		AND v.upload_license_digest=$2 AND v.upload_license_confirmed_at IS NOT NULL`, r.ID, digest)
	moderate(7, "hide", 200)
	f.exec("UPDATE core.resource_versions SET access='restricted' WHERE resource_id=$1", r.ID)
	moderate(8, "restore", 422)
	f.exec(`UPDATE core.resource_versions SET access='public',upload_license_version='',upload_license_digest='',
		upload_license_confirmed_at=NULL WHERE resource_id=$1`, r.ID)
	moderate(8, "restore", 409)
	f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND state='hidden' AND revision=8", r.ID)
}

type wp02ChunkedBody struct{ io.ReadSeekCloser }

func (r wp02ChunkedBody) Read(p []byte) (int, error) {
	return r.ReadSeekCloser.Read(p[:min(len(p), 1000)])
}

func TestWave1WP02PartialZIPTransfer(t *testing.T) {
	db, store := wp02DB(t, false)
	hook := &wp02Hook{}
	hook.suffix = strings.Repeat("x", 128<<10)
	api, _, m := buildStorageTestAPI(t, db, store, hook)
	var id string
	if err := db.Owner.QueryRow(t.Context(), `SELECT f.id::text FROM core.resources r
		JOIN core.resource_files f ON f.version_id=r.active_version_id WHERE r.state='published' LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	pack := decode[wp02Path](t, m.do("POST", resourceList+"/packages", fmt.Sprintf(`{"file_ids":[%q]}`, id), 200))
	// Locate the uncompressed entry payload independently of ZIP headers.
	complete := m.do("GET", strings.TrimPrefix(pack.Path, "/api/v1/"), "", 200)
	offset := strings.Index(complete.Body.String(), "Limits and continuity")
	if offset <= 0 || len(hook.outcomes) != 1 || !hook.outcomes[0].Completed {
		t.Fatalf("invalid ZIP fixture: offset=%d outcomes=%+v", offset, hook.outcomes)
	}
	// Exercise both a short write inside CopyN and one in the last buffered ZIP flush.
	for _, partial := range []int64{49157, hook.outcomes[0].BytesWritten - 1, 4097} {
		// Small reads can leave bytes in the ZIP buffer when the writer disconnects.
		hook.chunked = partial == 4097
		hook.outcomes = nil
		fw := &failingResponseWriter{failAfter: int64(offset) + partial}
		req := httptest.NewRequest(http.MethodGet, pack.Path, nil)
		for _, cookie := range m.cookies {
			req.AddCookie(cookie)
		}
		func() {
			defer func() {
				if v := recover(); v != http.ErrAbortHandler {
					t.Fatalf("expected stream abort, got %v", v)
				}
			}()
			api.ServeHTTP(fw, req)
		}()
		if fw.written != fw.failAfter || len(hook.outcomes) != 1 || hook.outcomes[0].Completed || hook.outcomes[0].BytesWritten != partial {
			t.Fatalf("wrote %d payload bytes: %+v", fw.written-int64(offset), hook.outcomes)
		}
	}
}

type wp02Hook struct {
	stampTransferExt
	chunked bool
	reject  string
	pending chan struct{}
}

func (h *wp02Hook) TransformFile(ctx context.Context, in FileTransferInput, open func() (io.ReadCloser, error)) (*FileTransferResult, bool, error) {
	if in.CancelTransfer == nil {
		return nil, false, errors.New("missing transfer cancellation")
	}
	if h.pending != nil {
		go func() {
			select {
			case <-h.pending:
				in.CancelTransfer()
			case <-ctx.Done():
			}
		}()
		_, err := open()
		if errors.Is(err, context.Canceled) {
			return nil, false, appcore.NewError(429, "rate_limited", "Transfer canceled")
		}
		return nil, false, errors.New("open did not observe cancellation")
	}
	if in.InPackage && in.FileID == h.reject {
		return nil, false, appcore.NewError(429, "rate_limited", "Package allowance exhausted")
	}
	result, handled, err := h.stampTransferExt.TransformFile(ctx, in, open)
	if h.chunked && result != nil {
		result.Body = wp02ChunkedBody{result.Body}
	}
	return result, handled, err
}

type wp02BlockedOpen struct {
	storage.Driver
	pending chan struct{}
}

func (d *wp02BlockedOpen) Open(ctx context.Context, _ string) (io.ReadCloser, error) {
	close(d.pending)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(3 * time.Second):
		return nil, errors.New("timeout")
	}
}

type wp02Path struct {
	Path string `json:"download_path"`
}

func TestWave1WP02TransferAndReports(t *testing.T) {
	db, store := wp02DB(t, true)
	gate := &mockEligibilityExt{cap: "test.eligibility", blocked: map[string][]string{}}
	rights := &mockEntitlementExt{cap: "test.access", allowed: true, feature: "plan"}
	hook := &wp02Hook{}
	_, admin, m := buildStorageTestAPI(t, db, store, gate, rights, hook)
	f := reviewFixture{root: admin, member: m, owner: db.Owner}
	// Public content may use stronger protection without inheriting restricted eligibility.
	publish := func(access string) (resourceResult, string) {
		t.Helper()
		asset := uploadResourceAsset(t, m, access+".txt", []byte(access))
		body := wp02Body(t, db, asset.Asset, access, "unknown")
		r := decode[resourceResult](t, m.do("POST", resourceList, body, 200))
		sub := decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", rev1, 200))
		admin.do("POST", decisionPath(sub.Task), `{"action":"approve","expected_revision":1}`, 200)
		detail := decode[struct {
			Access  string
			Version struct {
				Access string
				Files  []struct{ ID string }
			}
		}](t, m.do("GET", "resources/"+r.Code, "", 200))
		if detail.Access != access || detail.Version.Access != access || len(detail.Version.Files) != 1 {
			t.Fatal(detail)
		}
		f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND access=$2 AND state='published'", r.ID, access)
		if access == "restricted" {
			edit := strings.Replace(body, `"access":"restricted"`, `"expected_revision":3`, 1)
			m.do("PUT", "resources/"+r.ID, edit, 200)
			f.count(1, `SELECT count(*) FROM core.resources r JOIN core.resource_versions v ON v.id=r.pending_version_id
				WHERE r.id=$1 AND r.access='restricted' AND v.access='restricted' AND v.state='draft'`, r.ID)
		}
		return r, detail.Version.Files[0].ID
	}
	pub, id1 := publish("public")
	r, id2 := publish("restricted")
	base := "resources/" + r.Code + "/files/" + id2
	ticket := decode[wp02Path](t, m.do("POST", base+"/download-ticket", "", 200))
	body := fmt.Sprintf(`{"file_ids":[%q,%q]}`, id1, id2)
	replay := m
	replay.headers = map[string]string{"Idempotency-Key": "wp02-package"}
	pack := decode[wp02Path](t, replay.do("POST", resourceList+"/packages", body, 200))
	path := strings.TrimPrefix(pack.Path, "/api/v1/")
	gate.blocked["resources.download.restricted"] = []string{"membership"}
	m.do("GET", "resources/"+pub.Code+"/files/"+id1+"/download", "", 200)
	m.do("GET", base+"/download", "", 403)
	m.do("POST", base+"/download-ticket", "", 403)
	m.do("GET", strings.TrimPrefix(ticket.Path, "/api/v1/"), "", 403)
	replay.do("POST", resourceList+"/packages", body, 403)
	wp02Problem(t, m.do("GET", path, "", 403), 403, "eligibility_required")
	delete(gate.blocked, "resources.download.restricted")
	gate.blocked["resources.download.public"] = []string{"membership"}
	wp02Problem(t, m.do("GET", path, "", 403), 403, "eligibility_required")
	delete(gate.blocked, "resources.download.public")
	rights.allowed = false
	wp02Problem(t, m.do("GET", path, "", 402), 402, "entitlement_required")
	wp02Problem(t, m.do("POST", resourceList+"/packages", body, 402), 402, "entitlement_required")
	rights.allowed = true
	hook.inputs = nil
	hook.outcomes = nil
	hook.reject = id2
	wp02Problem(t, m.do("GET", path, "", 429), 429, "rate_limited")
	if len(hook.outcomes) != 1 || hook.outcomes[0].Completed || hook.outcomes[0].BytesWritten != 0 || hook.outcomes[0].Status != 429 {
		t.Fatalf("unfinished package reservations: %+v", hook.outcomes)
	}
	hook.reject = ""
	m.do("GET", path, "", 200)
	if len(hook.outcomes) != 3 || !hook.outcomes[1].Completed || !hook.outcomes[2].Completed {
		t.Fatal(hook.outcomes)
	}
	m.do("GET", base+"/preview", "", 404)
	m.do("GET", base+"/download", "", 200)
	if len(hook.outcomes) != 4 || len(hook.inputs) != 4 || hook.inputs[3].DeliveryPurpose != DeliveryExplicitExport || hook.inputs[3].InPackage || hook.inputs[3].CancelTransfer == nil || hook.outcomes[3].BytesWritten != int64(len("restricted:east")) {
		t.Fatal("unmetered member download")
	}
	gate.blocked["report"] = []string{"membership"}
	request := "resources/" + r.ID + "/requests"
	wp02Problem(t, m.do("POST", request, `{"kind":"report","category":"spam","reason":"test"}`, 403), 403, "eligibility_required")
	receipt := decode[resourceResult](t, m.do("POST", request, `{"kind":"report","category":"copyright","reason":"test"}`, 200))
	if receipt.Task == "" {
		t.Fatal("missing complaint receipt")
	}
	hook.pending = make(chan struct{})
	store.Driver = &wp02BlockedOpen{store.Driver, hook.pending}
	wp02Problem(t, m.do("GET", base+"/download", "", 429), 429, "rate_limited")
}

func TestWave1WP02SignedDownload(t *testing.T) {
	db, store := wp02DB(t, false)
	var code, id, key string
	var size int64
	if err := db.Owner.QueryRow(t.Context(), `SELECT r.short_code,f.id::text,b.object_key,b.size_bytes FROM core.resources r
	    JOIN core.resource_files f ON f.version_id=r.active_version_id JOIN core.media_assets a ON a.id=f.media_asset_id
	    JOIN core.media_blobs b ON b.id=a.blob_id WHERE r.state='published' LIMIT 1`).Scan(&code, &id, &key, &size); err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile(filepath.Join(db.Config.StorageRoot, key))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method != http.MethodHead && r.Method != http.MethodGet) || r.URL.Path != "/files/"+key {
			t.Errorf("unexpected upstream request %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Length", fmt.Sprint(size))
		if r.Method == http.MethodGet {
			_, _ = w.Write(file)
		}
	}))
	defer server.Close()
	for k, v := range map[string]string{"DRIVER": "s3", "S3_ENDPOINT": server.URL, "S3_ACCESS_KEY": "example", "S3_SECRET_KEY": "example", "S3_PATH_STYLE": "true", "S3_REGION": "us-east-1", "S3_BUCKET": "files"} {
		t.Setenv("STUHELPER_STORAGE_"+k, v)
	}
	store.WithReadDrivers(storage.New().Driver)
	_, admin, m := buildStorageTestAPI(t, db, store)
	f := reviewFixture{root: admin, member: m, owner: db.Owner}
	f.exec("UPDATE core.media_blobs SET storage_driver='s3' WHERE object_key=$1", key)
	path := "resources/" + code + "/files/" + id + "/download"
	w := m.do("GET", path, "", 307)
	u, err := url.Parse(w.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(u.String(), server.URL+"/files/"+key+"?") || u.Query().Get("X-Amz-Signature") == "" || u.Query().Get("X-Amz-Expires") != "60" || w.Header().Get("Cache-Control") != "no-store" || w.Body.Len() != 0 {
		t.Fatal("invalid signed redirect")
	}
	if w.Header().Get(StreamStatusHeader) != "" {
		t.Fatal("a redirect must never start a full stream")
	}
	// A Mini Program must receive the authorized bytes on the API origin.
	// A redirect can lose the delivery policy or forward the session off-site.
	pair := decode[auth.TokenPair](t, m.do("POST", "auth/tokens", strings.Replace(localDevice, "native", "miniprogram", 1), 200))
	mp := mobileClient(t, m.api, pair)
	got := mp.do("GET", path, "", 200)
	if got.Header().Get("Location") != "" || got.Header().Get(StreamStatusHeader) != "200" || got.Header().Get("X-StuHelper-Delivery-Purpose") != "explicit_export" ||
		got.Header().Get("Cache-Control") != "no-store" || got.Body.String() != string(file) {
		t.Fatal("Mini Program download lost its file or authorization headers")
	}
	// Validate the byte ceiling from the manifest before touching the driver.
	f.exec("UPDATE core.media_blobs SET size_bytes=2147483649,stored_size_bytes=2147483649 WHERE object_key=$1", key)
	wp02Problem(t, m.do("POST", resourceList+"/packages", fmt.Sprintf(`{"file_ids":[%q]}`, id), 413), 413, "payload_too_large")
	f.exec("UPDATE core.resources SET access='restricted' WHERE short_code=$1", code)
	m.do("GET", path, "", 404)
}

type wp02Retired struct{}

func (wp02Retired) Error() string           { return "object cleanup cannot be verified" }
func (wp02Retired) RetiredUnverified() bool { return true }

func TestWave1WP02RetirementAndPeriodicRepair(t *testing.T) {
	ctx := t.Context()
	db, store := wp02DB(t, true)
	node := func(id string) ReplicaNode { return ReplicaNode{NodeID: id, DriverKind: "s3", AvailableBytes: 1 << 30} }
	p := newMockReplicaPool("test.replicas", node("a"))
	api, admin, m := buildStorageTestAPI(t, db, store, p)
	f := reviewFixture{root: admin, member: m, owner: db.Owner}
	status := func() int {
		t.Helper()
		r := decode[struct {
			Count *int `json:"under_replicated_blobs"`
		}](t, admin.do("GET", "admin/storage/status", "", 200))
		if r.Count == nil {
			t.Fatal("missing under-replication count")
		}
		return *r.Count
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	create := func(name string) (string, string) {
		t.Helper()
		asset := uploadResourceAsset(t, m, name+".txt", []byte(name))
		id, key := lookupAssetBlob(t, db, asset.Asset)
		check(store.ReplicateBlob(ctx, db.Runtime, id))
		return id, key
	}
	id, key := create("drain")
	if status() != 0 {
		t.Fatal("fully replicated object reported as deficient")
	}
	retired := fmt.Errorf("provider: %w", wp02Retired{})
	p.setDraining("a", true)
	p.deleteErr["a"] = retired
	check(TriggerStorageNodeDrain(ctx, api, "a"))
	check(store.DrainNode(ctx, db.Runtime, "a"))
	p.deleteErr["a"] = errors.New("terminal record retried")
	check(store.DrainNode(ctx, db.Runtime, "a"))
	const retiredRow = `SELECT count(*) FROM core.storage_replicas WHERE blob_id=$1 AND node_id=$2 AND state='retired_unverified'`
	f.count(1, retiredRow, id, "a")
	q := sqlc.New(db.Runtime)
	summary, err := q.ReadStoragePoolSummary(ctx)
	check(err)
	sources, err := q.ListHealthyBlobReplicas(ctx, id)
	check(err)
	active, err := q.ListActiveBlobReplicas(ctx, id)
	check(err)
	if summary.HealthyManagedReplicas != 0 || summary.DrainingManagedReplicas != 0 || len(sources) != 1 || sources[0].PoolKind != "primary" || len(active) != 1 || status() != 1 {
		t.Fatalf("retired replica still active: %+v %+v", summary, sources)
	}
	// The remote bytes still exist. A failed primary must not fall through
	// to that retired copy even when its provider could still open it.
	path := filepath.Join(db.Config.StorageRoot, key)
	ciphertext, err := os.ReadFile(path)
	check(err)
	check(os.Remove(path))
	if rc, err := store.OpenBlob(ctx, db.Runtime, id); err == nil {
		_ = rc.Close()
		t.Fatal("read a retired copy")
	}
	check(os.WriteFile(path, ciphertext, 0600))
	f.exec("UPDATE core.storage_replicas SET state='healthy' WHERE pool_kind='primary' AND blob_id=$1", id)
	p.addNode(node("b"))
	primaryID, primaryKey := create("primary")
	check(os.Remove(filepath.Join(db.Config.StorageRoot, primaryKey)))
	f.exec("UPDATE core.storage_replicas SET state='corrupt' WHERE pool_kind='primary' AND blob_id=$1", primaryID)
	if status() != 2 {
		t.Fatal("missing primary not counted")
	}
	first, err := q.UnderReplicatedBlobs(ctx, sqlc.UnderReplicatedBlobsParams{ManagedTarget: 1, BatchLimit: 1})
	check(err)
	if len(first.BlobIds) != 1 {
		t.Fatal(first)
	}
	second, err := q.UnderReplicatedBlobs(ctx, sqlc.UnderReplicatedBlobsParams{ManagedTarget: 1, BatchLimit: 1, AfterID: first.BlobIds[0]})
	check(err)
	if len(second.BlobIds) != 1 || first.BlobIds[0] >= second.BlobIds[0] {
		t.Fatal(first, second)
	}
	// Remove all upload and drain jobs. Only the registered periodic scan
	// on River startup can rediscover the two independently missing copies.
	f.exec("DELETE FROM platform.river_job WHERE kind LIKE 'storage_%'")
	f.startNotifications()
	deadline := time.Now().Add(15 * time.Second)
	for {
		var ready bool
		check(db.Runtime.QueryRow(ctx, `SELECT count(*) FILTER(WHERE kind='storage_backfill_replicas' AND state='completed')>=1
			AND count(*) FILTER(WHERE kind='storage_replicate_blob' AND state='completed')>=2 FROM platform.river_job`).Scan(&ready))
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("periodic repair did not complete, still missing %d", status())
		}
		time.Sleep(30 * time.Millisecond)
	}
	if status() != 0 {
		t.Fatal("deficit remained after periodic repair")
	}
	f.count(1, retiredRow, id, "a")
	f.count(1, "SELECT count(*) FROM core.storage_replicas WHERE blob_id=$1 AND node_id='b' AND state='healthy'", id)
	rc, err := store.OpenBlob(ctx, db.Runtime, primaryID)
	check(err)
	data, err := io.ReadAll(rc)
	check(err)
	check(rc.Close())
	if string(data) != "primary" {
		t.Fatal("wrong repaired content")
	}
	if _, err := os.Stat(filepath.Join(db.Config.StorageRoot, primaryKey)); err != nil {
		t.Fatal(err)
	}
}

func TestWave1WP02ReplicaStatAndGC(t *testing.T) {
	ctx := t.Context()
	db, store := wp02DB(t, true)
	p := newMockReplicaPool("test.replicas", ReplicaNode{NodeID: "remote", DriverKind: "s3", AvailableBytes: 1 << 30})
	_, admin, m := buildStorageTestAPI(t, db, store, p)
	f := reviewFixture{root: admin, member: m, owner: db.Owner}
	retired := fmt.Errorf("provider: %w", wp02Retired{})
	for _, operation := range []string{"placement", "verify", "read", "gc", "delete"} {
		t.Run(operation, func(t *testing.T) {
			asset := uploadResourceAsset(t, m, operation+".txt", []byte(operation))
			blob, key := lookupAssetBlob(t, db, asset.Asset)
			p.deleteErr["remote"] = nil
			p.statOverride = nil
			unavailable := func(string, string, int64) (int64, error) { return 0, retired }
			if operation == "placement" {
				p.statOverride = unavailable
			}
			if err := store.ReplicateBlob(ctx, db.Runtime, blob); err != nil {
				t.Fatal(err)
			}
			p.statOverride = unavailable
			p.deleteErr["remote"] = retired
			switch operation {
			case "verify":
				if err := store.VerifyReplicas(ctx, db.Runtime); err != nil {
					t.Fatal(err)
				}
			case "read":
				if err := os.Remove(filepath.Join(db.Config.StorageRoot, key)); err != nil {
					t.Fatal(err)
				}
				if _, err := store.StatBlob(ctx, db.Runtime, blob); err == nil || errors.As(err, new(wp02Retired)) {
					t.Fatal("terminal source returned", err)
				}
			case "gc", "delete":
				f.exec("UPDATE core.media_blobs SET state='deleting' WHERE id=$1", blob)
				if operation == "delete" {
					if err := store.DeleteBlob(ctx, db.Runtime, blob, "local", key); err != nil {
						t.Fatal(err)
					}
				} else if err := store.GCReplicas(ctx, db.Runtime, blob); err != nil {
					t.Fatal(err)
				}
				p.deleteErr["remote"] = errors.New("retried retired replica")
				if err := store.GCReplicas(ctx, db.Runtime, blob); err != nil {
					t.Fatal(err)
				}
				f.count(1, "SELECT count(*) FROM core.storage_replicas WHERE blob_id=$1 AND pool_kind='primary' AND state='deleted'", blob)
			}
			f.count(1, `SELECT count(*) FROM core.storage_replicas WHERE blob_id=$1 AND pool_kind='managed'
				AND state='retired_unverified' AND remote_key LIKE 'managed/%'`, blob)
		})
	}
}
