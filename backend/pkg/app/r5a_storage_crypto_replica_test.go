package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/resources"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/jackc/pgx/v5"
)

const (
	r5aKeyV1 = "r5a-storage-content-key-v1-0123456789abcdef0123456789"
	r5aKeyV2 = "r5a-storage-content-key-v2-fedcba9876543210fedcba9876"
	r5aKeyV3 = "r5a-storage-content-key-v3-aaaaaaaaaaaaaaaaaaaaaaaaaa"
)

type r5aStorageStatus struct {
	Driver                  string `json:"driver"`
	Healthy                 bool   `json:"healthy"`
	Blobs                   int64  `json:"blobs"`
	Bytes                   int64  `json:"bytes"`
	EncryptionEnabled       bool   `json:"encryption_enabled"`
	ActiveKeyID             string `json:"active_key_id"`
	RestrictedBlobs         int64  `json:"restricted_blobs"`
	PendingRewrapBlobs      int64  `json:"pending_rewrap_blobs"`
	ManagedReplicasHealthy  int64  `json:"managed_replicas_healthy"`
	ManagedReplicasCorrupt  int64  `json:"managed_replicas_corrupt"`
	ManagedReplicasDraining int64  `json:"managed_replicas_draining"`
}

type r5aRewrapResult struct {
	ActiveKeyID string `json:"active_key_id"`
	Rewrapped   int64  `json:"rewrapped"`
	Remaining   int64  `json:"remaining"`
	NextAfter   string `json:"next_after"`
	Done        bool   `json:"done"`
}

// mockReplicaPoolExt implements Extension + StorageReplicaProvider for testing
// managed multi-replica replication, failover, verification, draining, and GC.
type mockReplicaPoolExt struct {
	capName string
	mu      sync.Mutex
	nodes   map[string]ReplicaNode
	objects map[string]map[string][]byte // nodeID -> remoteKey -> bytes
	deletes []string
}

func newMockReplicaPool(capName string, nodes ...ReplicaNode) *mockReplicaPoolExt {
	m := &mockReplicaPoolExt{
		capName: capName,
		nodes:   map[string]ReplicaNode{},
		objects: map[string]map[string][]byte{},
	}
	for _, n := range nodes {
		m.nodes[n.NodeID] = n
		m.objects[n.NodeID] = map[string][]byte{}
	}
	return m
}

func (m *mockReplicaPoolExt) Capability() string { return m.capName }
func (m *mockReplicaPoolExt) Register(*API)      {}

func (m *mockReplicaPoolExt) ListWritableNodes(_ context.Context, minFreeBytes int64, excludeNodes []string) ([]ReplicaNode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ex := map[string]bool{}
	for _, id := range excludeNodes {
		ex[id] = true
	}
	var out []ReplicaNode
	for _, n := range m.nodes {
		if ex[n.NodeID] || n.Draining || n.ReadOnly || n.AvailableBytes < minFreeBytes {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

func (m *mockReplicaPoolExt) IsNodeDraining(_ context.Context, nodeID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.nodes[nodeID]
	if !ok {
		return true, nil
	}
	return n.Draining, nil
}

func (m *mockReplicaPoolExt) PutReplica(_ context.Context, nodeID, objectKey string, src io.ReadSeeker, size int64) (ReplicaPutResult, error) {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return ReplicaPutResult{}, err
	}
	data, err := io.ReadAll(io.LimitReader(src, size+1))
	if err != nil {
		return ReplicaPutResult{}, err
	}
	if int64(len(data)) != size {
		return ReplicaPutResult{}, errors.New("unexpected size")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.objects[nodeID]; !ok {
		return ReplicaPutResult{}, objectstore.ErrNotFound
	}
	remoteKey := "managed/" + nodeID + "/" + objectKey
	m.objects[nodeID][remoteKey] = data
	return ReplicaPutResult{RemoteKey: remoteKey, RemoteRevision: "rev-1"}, nil
}

func (m *mockReplicaPoolExt) OpenReplica(_ context.Context, nodeID, remoteKey string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.objects[nodeID][remoteKey]
	if !ok {
		return nil, objectstore.ErrNotFound
	}
	cp := append([]byte(nil), data...)
	return io.NopCloser(bytes.NewReader(cp)), nil
}

func (m *mockReplicaPoolExt) OpenReplicaRange(_ context.Context, nodeID, remoteKey string, offset, length int64) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.objects[nodeID][remoteKey]
	if !ok {
		return nil, objectstore.ErrNotFound
	}
	if offset < 0 || offset > int64(len(data)) {
		return nil, objectstore.ErrNotFound
	}
	end := min(offset+length, int64(len(data)))
	cp := append([]byte(nil), data[offset:end]...)
	return io.NopCloser(bytes.NewReader(cp)), nil
}

func (m *mockReplicaPoolExt) StatReplica(_ context.Context, nodeID, remoteKey string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.objects[nodeID][remoteKey]
	if !ok {
		return 0, objectstore.ErrNotFound
	}
	return int64(len(data)), nil
}

func (m *mockReplicaPoolExt) DeleteReplica(_ context.Context, nodeID, remoteKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.objects[nodeID][remoteKey]; !ok {
		return objectstore.ErrNotFound
	}
	delete(m.objects[nodeID], remoteKey)
	m.deletes = append(m.deletes, nodeID+":"+remoteKey)
	return nil
}

func (m *mockReplicaPoolExt) corruptByte(nodeID string, offset int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, data := range m.objects[nodeID] {
		cp := append([]byte(nil), data...)
		cp[offset] ^= 0x55
		m.objects[nodeID][k] = cp
	}
}

func (m *mockReplicaPoolExt) setDraining(nodeID string, draining bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.nodes[nodeID]
	n.Draining = draining
	m.nodes[nodeID] = n
}

func uploadResourceAsset(t *testing.T, c client, filename string, payload []byte) media.Upload {
	t.Helper()
	sum := sha256.Sum256(payload)
	body := fmt.Sprintf(`{"purpose":"resource_file","filename":%q,"declared_size":%d,"expected_sha256":%q}`, filename, len(payload), hex.EncodeToString(sum[:]))
	u := decode[media.Upload](t, c.do("POST", "media/uploads?school=east", body, 200))
	const chunkSize = 4 << 20
	for offset := 0; offset < len(payload); offset += chunkSize {
		end := min(offset+chunkSize, len(payload))
		up := c
		up.headers = map[string]string{
			"Content-Type":  "application/octet-stream",
			"Upload-Offset": fmt.Sprint(offset),
		}
		resp := up.doReader("PATCH", "media/uploads/"+u.ID+"/content", bytes.NewReader(payload[offset:end]), 200)
		u = decode[media.Upload](t, resp)
	}
	if u.State != "ready" || u.Asset == "" {
		t.Fatalf("upload not ready: %+v", u)
	}
	return u
}

type noopWatermarkHook struct {
	capName string
	seen    []byte
}

func (h *noopWatermarkHook) Capability() string { return h.capName }
func (h *noopWatermarkHook) Register(*API)      {}
func (h *noopWatermarkHook) TransformFile(_ context.Context, in FileTransferInput, open func() (io.ReadCloser, error)) (*FileTransferResult, bool, error) {
	if !strings.HasSuffix(in.FileName, ".txt") || in.Inline {
		return nil, false, nil
	}
	rc, err := open()
	if err != nil {
		return nil, false, err
	}
	raw, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		return nil, false, err
	}
	h.seen = raw
	stamped := append(append([]byte(nil), raw...), []byte("\n--stamped")...)
	return &FileTransferResult{
		Body: struct {
			*bytes.Reader
			io.Closer
		}{bytes.NewReader(stamped), io.NopCloser(nil)},
		Size: int64(len(stamped)),
	}, true, nil
}

func TestR5aPolicyCountStrictly21(t *testing.T) {
	t.Parallel()
	b := New()
	var buf bytes.Buffer
	if err := b.ExportI18nKeys(&buf); err != nil {
		t.Fatal(err)
	}
	var exported map[string][]string
	if err := json.Unmarshal(buf.Bytes(), &exported); err != nil {
		t.Fatal(err)
	}
	titles := 0
	for _, k := range exported["policies"] {
		if strings.HasSuffix(k, ".title") {
			titles++
		}
	}
	if titles != 21 {
		t.Fatalf("public core policy budget violation: got %d, want strictly 21", titles)
	}
}

func TestR5aDuplicateReplicaProviderFailsStartup(t *testing.T) {
	t.Parallel()
	p1 := newMockReplicaPool("test.replica.one")
	p2 := newMockReplicaPool("test.replica.two")
	if _, err := New(p1, p2).Build(Config{Origins: localOrigin, CursorKey: strings.Repeat("c", 32)}, nil); err == nil || !strings.Contains(err.Error(), "duplicate StorageReplicaProvider") {
		t.Fatalf("expected duplicate StorageReplicaProvider error, got %v", err)
	}
}

func TestR5aRestrictedEncryptionUploadRangeWatermarkAndKEKRewrap(t *testing.T) {
	// Uses t.Setenv for storage encryption keys (not t.Parallel).
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEY", r5aKeyV1)
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEYS_PREV", "")
	t.Setenv("STUHELPER_STORAGE_RESTRICTED_PURPOSES", "resource_file")
	t.Setenv("STUHELPER_STORAGE_MANAGED_REPLICAS", "0")

	ctx := t.Context()
	cfg := Config{DevSeed: true, Origins: localOrigin, LocalAuth: true, CursorKey: strings.Repeat("k", 32)}
	dbFix := testdb.Open(t, New(), cfg, &seeded)

	buildClients := func(ext ...Extension) (*API, client, client) {
		api, err := New(ext...).Build(dbFix.Config, dbFix.Runtime)
		if err != nil {
			t.Fatal(err)
		}
		root := client{t: t, api: api}
		root.login("admin")
		member := client{t: t, api: api}
		p := member.login("member")
		if p.ConsentRequired {
			member.do("POST", "auth/consents", defaultConsentsBody, 200)
		}
		return api, root, member
	}

	api1, root, member := buildClients()
	status := decode[r5aStorageStatus](t, root.do("GET", "admin/storage/status", "", 200))
	if !status.EncryptionEnabled || len(status.ActiveKeyID) != 16 {
		t.Fatalf("expected encryption enabled, got %+v", status)
	}
	v1KeyID := status.ActiveKeyID

	// Lookup seeded category & course.
	var catID, courseID string
	if err := dbFix.Owner.QueryRow(ctx, `SELECT k.id::text, c.id::text FROM core.schools s
 JOIN core.resource_categories k ON k.school_id=s.id AND k.slug='slides'
 JOIN core.courses c ON c.school_id=s.id AND c.course_code='MATH101'
 WHERE s.slug='east'`).Scan(&catID, &courseID); err != nil {
		t.Fatal(err)
	}

	// Build a 2.5 MiB binary PDF-like or text payload with distinctive markers across 3 chunks.
	const bigSize = 2*objectstore.SHCEChunkSize + objectstore.SHCEChunkSize/2 // 2.5 MiB
	bigData := bytes.Repeat([]byte("STUHELPER-SECRET-LINE-0123456789\n"), int(bigSize/33)+1)[:bigSize]
	bigAsset := uploadResourceAsset(t, member, "big-notes.txt", bigData)
	smallData := []byte("X") // 1B boundary
	smallAsset := uploadResourceAsset(t, member, "one-byte.txt", smallData)

	// Verify on-disk ciphertext is SHCE v1 encrypted, exact S_stored(L), and leaks zero plaintext.
	var blobID, objKey, protClass string
	var storedSize int64
	if err := dbFix.Owner.QueryRow(ctx, `SELECT b.id::text, b.object_key, b.protection_class, b.stored_size_bytes
 FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id WHERE a.id=$1`, bigAsset.Asset).Scan(&blobID, &objKey, &protClass, &storedSize); err != nil {
		t.Fatal(err)
	}
	wantStored, _ := objectstore.SHCEStoredSize(bigSize)
	if protClass != "restricted" || storedSize != wantStored {
		t.Fatalf("blob metadata mismatch: class=%q stored=%d want=%d", protClass, storedSize, wantStored)
	}
	diskBytes, err := os.ReadFile(filepath.Join(dbFix.Config.StorageRoot, objKey))
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(diskBytes)) != wantStored || string(diskBytes[:4]) != "SHCE" {
		t.Fatalf("disk ciphertext header/len mismatch: len=%d magic=%q", len(diskBytes), string(diskBytes[:4]))
	}
	if bytes.Contains(diskBytes, []byte("STUHELPER-SECRET-LINE")) {
		t.Fatal("plaintext leaked into on-disk ciphertext!")
	}

	// Create, submit, and approve a resource containing both restricted files.
	createBody := fmt.Sprintf(`{"title":"Encrypted Calculus","origin_kind":"original","category_id":%q,"course_id":%q,"media_asset_ids":[%q,%q]}`, catID, courseID, bigAsset.Asset, smallAsset.Asset)
	created := decode[resourceResult](t, member.do("POST", "schools/east/resources", createBody, 200))
	submitted := decode[resourceResult](t, member.do("POST", "resources/"+created.ID+"/submit", `{"expected_revision":1}`, 200))
	root.do("POST", decisionPath(submitted.Task), `{"action":"approve","expected_revision":1}`, 200)

	detail := decode[struct {
		Version struct {
			Files []struct {
				ID string `json:"id"`
			} `json:"files"`
		} `json:"version"`
	}](t, member.do("GET", "resources/"+created.Code, "", 200))
	if len(detail.Version.Files) != 2 {
		t.Fatalf("expected 2 files, got %+v", detail.Version.Files)
	}
	bigFileID := detail.Version.Files[0].ID
	smallFileID := detail.Version.Files[1].ID

	// Full download returns exact 2.5 MiB plaintext.
	dlPath := fmt.Sprintf("resources/%s/files/%s/download", created.Code, bigFileID)
	fullResp := member.do("GET", dlPath, "", 200)
	if !bytes.Equal(fullResp.Body.Bytes(), bigData) {
		t.Fatalf("full download mismatch: got %d bytes", fullResp.Body.Len())
	}

	// HTTP Range matrix through real Huma/Chi stack.
	rangeTests := []struct {
		header string
		want   []byte
		cr     string
	}{
		{"bytes=0-0", bigData[0:1], fmt.Sprintf("bytes 0-0/%d", bigSize)},
		{fmt.Sprintf("bytes=%d-%d", bigSize-1, bigSize-1), bigData[bigSize-1 : bigSize], fmt.Sprintf("bytes %d-%d/%d", bigSize-1, bigSize-1, bigSize)},
		{fmt.Sprintf("bytes=%d-%d", objectstore.SHCEChunkSize-1, objectstore.SHCEChunkSize), bigData[objectstore.SHCEChunkSize-1 : objectstore.SHCEChunkSize+1], fmt.Sprintf("bytes %d-%d/%d", objectstore.SHCEChunkSize-1, objectstore.SHCEChunkSize, bigSize)},
		{fmt.Sprintf("bytes=%d-%d", objectstore.SHCEChunkSize-5, 2*objectstore.SHCEChunkSize+5), bigData[objectstore.SHCEChunkSize-5 : 2*objectstore.SHCEChunkSize+6], fmt.Sprintf("bytes %d-%d/%d", objectstore.SHCEChunkSize-5, 2*objectstore.SHCEChunkSize+5, bigSize)},
		{"bytes=-128", bigData[bigSize-128:], fmt.Sprintf("bytes %d-%d/%d", bigSize-128, bigSize-1, bigSize)},
	}
	for _, rt := range rangeTests {
		rc := member
		rc.headers = map[string]string{"Range": rt.header}
		resp := rc.do("GET", dlPath, "", 206)
		if resp.Header().Get("Content-Range") != rt.cr || !bytes.Equal(resp.Body.Bytes(), rt.want) {
			t.Fatalf("range %s: cr=%q len=%d want=%d", rt.header, resp.Header().Get("Content-Range"), resp.Body.Len(), len(rt.want))
		}
	}
	// Out-of-bounds Range returns 416.
	oob := member
	oob.headers = map[string]string{"Range": fmt.Sprintf("bytes=%d-%d", bigSize+10, bigSize+20)}
	oob.do("GET", dlPath, "", 416)

	// ZIP package transparently decrypts restricted files.
	pkg := decode[struct {
		ID   string `json:"id"`
		Path string `json:"download_path"`
	}](t, member.do("POST", "schools/east/resources/packages", fmt.Sprintf(`{"file_ids":[%q,%q]}`, bigFileID, smallFileID), 200))
	zipResp := member.do("GET", strings.TrimPrefix(pkg.Path, "/api/v1/"), "", 200)
	zr, err := zip.NewReader(bytes.NewReader(zipResp.Body.Bytes()), int64(zipResp.Body.Len()))
	if err != nil || len(zr.File) != 2 {
		t.Fatalf("zip read: %v count=%d", err, len(zr.File))
	}
	zrc, _ := zr.File[1].Open()
	smallFromZip, _ := io.ReadAll(zrc)
	_ = zrc.Close()
	if string(smallFromZip) != "X" {
		t.Fatalf("zip small file mismatch: %q", string(smallFromZip))
	}

	// FileTransferHook (e.g. watermark) receives decrypted plaintext transparently!
	wmHook := &noopWatermarkHook{capName: "test.watermark"}
	_, _, wmMember := buildClients(wmHook)
	smallDLPath := fmt.Sprintf("resources/%s/files/%s/download", created.Code, smallFileID)
	wmResp := wmMember.do("GET", smallDLPath, "", 200)
	if string(wmHook.seen) != "X" || wmResp.Body.String() != "X\n--stamped" {
		t.Fatalf("watermark hook mismatch: seen=%q body=%q", string(wmHook.seen), wmResp.Body.String())
	}
	_ = api1

	// Rotate KEK online: V2 active + V1 prev.
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEY", r5aKeyV2)
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEYS_PREV", r5aKeyV1)
	_, root2, member2 := buildClients()

	// Reads still work under V1 prev key before rewrap.
	rc2 := member2
	rc2.headers = map[string]string{"Range": "bytes=0-15"}
	if got := rc2.do("GET", dlPath, "", 206); !bytes.Equal(got.Body.Bytes(), bigData[:16]) {
		t.Fatal("range read under prev KEK failed")
	}
	status2 := decode[r5aStorageStatus](t, root2.do("GET", "admin/storage/status", "", 200))
	if status2.ActiveKeyID == v1KeyID || status2.PendingRewrapBlobs < 2 || status2.RestrictedBlobs < 2 {
		t.Fatalf("unexpected pre-rewrap status: %+v", status2)
	}

	// Delegated non-superadmin with storage.manage must provide a reason.
	storageMgrRole := root2.createRole("storage_mgr", "storage.manage", "storage.read")
	bindingID := root2.grant("member", storageMgrRole, "")
	defer root2.do("DELETE", "admin/bindings/"+bindingID, "", 204)

	member2.do("POST", "admin/storage/rewrap-keys", `{"limit":10}`, 422)
	rewrapReq := member2
	rewrapReq.headers = map[string]string{"Idempotency-Key": "r5a-rewrap-key-001"}
	rewrap1 := decode[r5aRewrapResult](t, rewrapReq.do("POST", "admin/storage/rewrap-keys", `{"limit":10,"reason":"Quarterly KEK rotation"}`, 200))
	if rewrap1.Rewrapped < 2 || rewrap1.Remaining != 0 || !rewrap1.Done || rewrap1.ActiveKeyID != status2.ActiveKeyID {
		t.Fatalf("unexpected rewrap result: %+v", rewrap1)
	}
	// Replay with same Idempotency-Key returns identical result.
	rewrapReplay := decode[r5aRewrapResult](t, rewrapReq.do("POST", "admin/storage/rewrap-keys", `{"limit":10,"reason":"Quarterly KEK rotation"}`, 200))
	if rewrapReplay != rewrap1 {
		t.Fatalf("idempotent replay mismatch: %+v vs %+v", rewrapReplay, rewrap1)
	}
	// Verify audit log recorded reason.
	var auditCount int
	if err := dbFix.Owner.QueryRow(ctx, `SELECT count(*) FROM platform.audit_logs WHERE action='storage.keys.rewrap' AND reason='Quarterly KEK rotation'`).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("missing rewrap audit: count=%d err=%v", auditCount, err)
	}

	// Drop V1 completely: V2-only reads still succeed without touching physical ciphertext!
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEY", r5aKeyV2)
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEYS_PREV", "")
	_, _, memberV2Only := buildClients()
	if got := memberV2Only.do("GET", dlPath, "", 200); !bytes.Equal(got.Body.Bytes(), bigData) {
		t.Fatal("download after removing V1 failed")
	}

	// Switch to unrelated V3 (missing V2): returns 503 encryption_unavailable AND keeps replicas healthy!
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEY", r5aKeyV3)
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEYS_PREV", "")
	_, _, memberMissingKEK := buildClients()
	errResp := memberMissingKEK.do("GET", dlPath, "", 503)
	var prob appcore.Problem
	if err := json.Unmarshal(errResp.Body.Bytes(), &prob); err != nil || prob.Code != "encryption_unavailable" {
		t.Fatalf("expected 503 encryption_unavailable, got %d %s", errResp.Code, errResp.Body.String())
	}
	var healthyCount int
	if err := dbFix.Owner.QueryRow(ctx, `SELECT count(*) FROM core.storage_replicas WHERE blob_id=$1 AND state='healthy'`, blobID).Scan(&healthyCount); err != nil || healthyCount != 1 {
		t.Fatalf("missing KEK must never mark replica corrupt: healthy=%d err=%v", healthyCount, err)
	}
}

func TestR5aManagedReplicaFailoverVerifyDrainAndGC(t *testing.T) {
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEY", r5aKeyV1)
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEYS_PREV", "")
	t.Setenv("STUHELPER_STORAGE_RESTRICTED_PURPOSES", "resource_file")
	t.Setenv("STUHELPER_STORAGE_MANAGED_REPLICAS", "2")

	ctx := t.Context()
	cfg := Config{DevSeed: true, Origins: localOrigin, LocalAuth: true, CursorKey: strings.Repeat("r", 32)}
	dbFix := testdb.Open(t, New(), cfg, &seeded)

	poolExt := newMockReplicaPool(
		"test.managed_pool",
		ReplicaNode{NodeID: "node-a", DriverKind: "bhpan", AvailableBytes: 100 << 20, Priority: 10},
		ReplicaNode{NodeID: "node-b", DriverKind: "bhpan", AvailableBytes: 100 << 20, Priority: 5},
	)
	storeExt := storage.NewAt(dbFix.Config.StorageRoot)
	var customBuiltins []Extension
	for _, e := range builtins(dbFix.Config) {
		if e.Capability() == "storage" {
			customBuiltins = append(customBuiltins, storeExt)
			continue
		}
		if m, ok := e.(*media.Extension); ok {
			m.Storage = storeExt
		}
		if r, ok := e.(*resources.Extension); ok {
			r.Storage = storeExt
		}
		customBuiltins = append(customBuiltins, e)
	}
	customBuiltins = append(customBuiltins, poolExt)
	api, err := appcore.New(func(Config) []Extension { return customBuiltins }).Build(dbFix.Config, dbFix.Runtime)
	if err != nil {
		t.Fatal(err)
	}

	root := client{t: t, api: api}
	root.login("admin")
	member := client{t: t, api: api}
	if p := member.login("member"); p.ConsentRequired {
		member.do("POST", "auth/consents", defaultConsentsBody, 200)
	}

	var catID, courseID string
	if err := dbFix.Owner.QueryRow(ctx, `SELECT k.id::text, c.id::text FROM core.schools s
 JOIN core.resource_categories k ON k.school_id=s.id AND k.slug='slides'
 JOIN core.courses c ON c.school_id=s.id AND c.course_code='MATH101'
 WHERE s.slug='east'`).Scan(&catID, &courseID); err != nil {
		t.Fatal(err)
	}

	const payloadSize = 2*objectstore.SHCEChunkSize + 4096
	rawRand := make([]byte, payloadSize/2+32)
	_, _ = rand.Read(rawRand)
	payload := []byte(hex.EncodeToString(rawRand))[:payloadSize]
	copy(payload[:32], []byte("PLAINTEXT-MARKER-MUST-NOT-LEAK!!"))
	asset := uploadResourceAsset(t, member, "replicated.txt", payload)

	createBody := fmt.Sprintf(`{"title":"Replicated File","origin_kind":"original","category_id":%q,"course_id":%q,"media_asset_ids":[%q]}`, catID, courseID, asset.Asset)
	created := decode[resourceResult](t, member.do("POST", "schools/east/resources", createBody, 200))
	submitted := decode[resourceResult](t, member.do("POST", "resources/"+created.ID+"/submit", `{"expected_revision":1}`, 200))
	root.do("POST", decisionPath(submitted.Task), `{"action":"approve","expected_revision":1}`, 200)
	detail := decode[struct {
		Version struct {
			Files []struct {
				ID string `json:"id"`
			} `json:"files"`
		} `json:"version"`
	}](t, member.do("GET", "resources/"+created.Code, "", 200))
	fileID := detail.Version.Files[0].ID

	var blobID, objKey string
	if err := dbFix.Owner.QueryRow(ctx, `SELECT b.id::text, b.object_key FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id WHERE a.id=$1`, asset.Asset).Scan(&blobID, &objKey); err != nil {
		t.Fatal(err)
	}

	// Replicate to both managed nodes and confirm ciphertext-only landing.
	if err := storeExt.ReplicateBlob(ctx, dbFix.Runtime, blobID); err != nil {
		t.Fatal(err)
	}
	poolExt.mu.Lock()
	for _, nid := range []string{"node-a", "node-b"} {
		if len(poolExt.objects[nid]) != 1 {
			t.Fatalf("expected 1 encrypted object on %s, got %d", nid, len(poolExt.objects[nid]))
		}
		for _, raw := range poolExt.objects[nid] {
			if string(raw[:4]) != "SHCE" || bytes.Contains(raw, []byte("PLAINTEXT-MARKER")) {
				t.Fatalf("managed node %s did not receive pure SHCE ciphertext", nid)
			}
		}
	}
	poolExt.mu.Unlock()

	// Check ReadStoragePoolSummary & StorageNodeReplicaStats SDK helpers.
	var summary StoragePoolSummary
	var statsA StorageNodeStats
	if err := pgx.BeginFunc(ctx, dbFix.Runtime, func(tx pgx.Tx) error {
		var err error
		summary, err = ReadStoragePoolSummary(ctx, tx)
		if err != nil {
			return err
		}
		statsA, err = StorageNodeReplicaStats(ctx, tx, "node-a")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if summary.HealthyManagedReplicas != 2 || summary.TotalRestrictedBlobs != 1 || statsA.ActiveReplicas != 1 {
		t.Fatalf("unexpected stats: summary=%+v statsA=%+v", summary, statsA)
	}

	// Corrupt primary file chunk 1 on disk -> HTTP download seamlessly fails over to managed replica and marks primary corrupt!
	primaryPath := filepath.Join(dbFix.Config.StorageRoot, objKey)
	origPrimary, err := os.ReadFile(primaryPath)
	if err != nil {
		t.Fatal(err)
	}
	badPrimary := append([]byte(nil), origPrimary...)
	badPrimary[objectstore.SHCEHeaderSize+objectstore.SHCEFrameSize+128] ^= 0xff
	if err := os.WriteFile(primaryPath, badPrimary, 0600); err != nil {
		t.Fatal(err)
	}

	dlPath := fmt.Sprintf("resources/%s/files/%s/download", created.Code, fileID)
	dlResp := member.do("GET", dlPath, "", 200)
	if !bytes.Equal(dlResp.Body.Bytes(), payload) {
		t.Fatal("failover download from managed replica returned wrong bytes")
	}
	var primaryState string
	if err := dbFix.Owner.QueryRow(ctx, `SELECT state FROM core.storage_replicas WHERE blob_id=$1 AND pool_kind='primary'`, blobID).Scan(&primaryState); err != nil || primaryState != "corrupt" {
		t.Fatalf("expected primary replica marked corrupt, got %q err=%v", primaryState, err)
	}

	// Corrupt node-a chunk 0, 1, and 2 (so random chunk verification always catches it) -> VerifyReplicas marks node-a corrupt.
	poolExt.corruptByte("node-a", int(objectstore.SHCEHeaderSize+10))
	poolExt.corruptByte("node-a", int(objectstore.SHCEHeaderSize+objectstore.SHCEFrameSize+10))
	poolExt.corruptByte("node-a", int(objectstore.SHCEHeaderSize+2*objectstore.SHCEFrameSize+10))
	if err := storeExt.VerifyReplicas(ctx, dbFix.Runtime); err != nil {
		t.Fatal(err)
	}
	var nodeAState string
	if err := dbFix.Owner.QueryRow(ctx, `SELECT state FROM core.storage_replicas WHERE blob_id=$1 AND node_id='node-a'`, blobID).Scan(&nodeAState); err != nil || nodeAState != "corrupt" {
		t.Fatalf("expected node-a marked corrupt by VerifyReplicas, got %q err=%v", nodeAState, err)
	}

	// Now ONLY node-b has a healthy copy! Drain node-b -> MUST restore & verify primary BEFORE deleting node-b!
	poolExt.setDraining("node-b", true)
	if err := TriggerStorageNodeDrain(ctx, api, "node-b"); err != nil {
		t.Fatal(err)
	}
	if err := storeExt.DrainNode(ctx, dbFix.Runtime, "node-b"); err != nil {
		t.Fatal(err)
	}
	// Primary must now be restored & healthy on disk and DB, and node-b deleted!
	var nodeBState string
	if err := dbFix.Owner.QueryRow(ctx, `SELECT state FROM core.storage_replicas WHERE blob_id=$1 AND pool_kind='primary'`, blobID).Scan(&primaryState); err != nil || primaryState != "healthy" {
		t.Fatalf("expected primary restored to healthy during drain, got %q err=%v", primaryState, err)
	}
	if err := dbFix.Owner.QueryRow(ctx, `SELECT state FROM core.storage_replicas WHERE blob_id=$1 AND node_id='node-b'`, blobID).Scan(&nodeBState); err != nil || nodeBState != "deleted" {
		t.Fatalf("expected node-b marked deleted after safe drain, got %q err=%v", nodeBState, err)
	}
	var statsB StorageNodeStats
	if err := pgx.BeginFunc(ctx, dbFix.Runtime, func(tx pgx.Tx) error {
		var err error
		statsB, err = StorageNodeReplicaStats(ctx, tx, "node-b")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if statsB.ActiveReplicas != 0 || statsB.DrainingReplicas != 0 {
		t.Fatalf("expected node-b completely drained, got %+v", statsB)
	}
	// Download from restored primary succeeds with exact bytes!
	if got := member.do("GET", dlPath, "", 200); !bytes.Equal(got.Body.Bytes(), payload) {
		t.Fatal("download from drain-restored primary failed")
	}

	// Verify DeleteBlob deletes managed replicas before primary.
	poolExt.setDraining("node-b", false)
	if err := storeExt.ReplicateBlob(ctx, dbFix.Runtime, blobID); err != nil {
		t.Fatal(err)
	}
	if err := storeExt.DeleteBlob(ctx, dbFix.Runtime, blobID, "local", objKey); err != nil {
		t.Fatal(err)
	}
	var nonDeleted int
	if err := dbFix.Owner.QueryRow(ctx, `SELECT count(*) FROM core.storage_replicas WHERE blob_id=$1 AND state<>'deleted'`, blobID).Scan(&nonDeleted); err != nil || nonDeleted != 0 {
		t.Fatalf("expected all replicas deleted after GC, got %d err=%v", nonDeleted, err)
	}
}
