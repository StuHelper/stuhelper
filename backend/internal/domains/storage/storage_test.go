package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc64"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	bhpanadapter "github.com/StuHelper/stuhelper/backend/pkg/storageadapter/bhpan"
)

type bhpanEntry struct {
	ID   string `json:"docid"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}
type bhpanDir struct {
	Dirs  []bhpanEntry `json:"dirs"`
	Files []bhpanEntry `json:"files"`
}
type bhpanParams map[string]any

const key = "blobs/ab/01999999-9999-7000-8000-000000000001"

func TestStreamTimeouts(t *testing.T) {
	c := client()
	transport := c.Transport.(*http.Transport)
	if c.Timeout != 0 || transport.DialContext == nil || transport.TLSHandshakeTimeout <= 0 || transport.ResponseHeaderTimeout <= 0 {
		t.Fatal("storage must bound connection setup and headers without timing out the stream")
	}
}

func TestDrivers(t *testing.T) {
	for _, kind := range []string{"local", "s3", "cos", "bhpan"} {
		t.Run(kind, func(t *testing.T) {
			var mu sync.Mutex
			var data []byte
			var recycled bool
			parts := 0
			purged := 0
			var host string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				path := strings.TrimPrefix(r.URL.Path, "/api/efast/v1/")
				q := r.URL.Query()
				if kind == "bhpan" && path != "/data" {
					var in bhpanParams
					_ = json.NewDecoder(r.Body).Decode(&in)
					send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
					switch path {
					case "dir/list", "recycle/list":
						d := bhpanDir{Dirs: []bhpanEntry{}, Files: []bhpanEntry{}}
						if path == "dir/list" && in["docid"] == "root" {
							d.Dirs = []bhpanEntry{{ID: "shard", Name: "ab"}}
						} else if data != nil && recycled == (path == "recycle/list") {
							d.Files = []bhpanEntry{{ID: "obj", Name: key[9:], Size: int64(len(data))}}
						}
						send(d)
					case "dir/create":
						send(bhpanEntry{ID: "shard"})
					case "file/osbeginupload", "file/osinitmultiupload":
						send(bhpanParams{"docid": "obj", "rev": "v", "uploadid": "up", "authrequest": []string{"PUT", host + "/data"}})
					case "file/osuploadpart":
						i, _, _ := strings.Cut(in["parts"].(string), "-")
						send(bhpanParams{"authrequests": bhpanParams{i: []string{"PUT", host + "/data"}}})
						parts++
					case "file/oscompleteupload":
						m := multipart.NewWriter(w)
						w.Header().Set("Content-Type", m.FormDataContentType())
						_ = m.WriteField("xml", "<x/>")
						_ = m.WriteField("grant", fmt.Sprintf(`{"authrequest":["POST","%s/data"]}`, host))
						_ = m.Close()
					case "file/osendupload":
						w.WriteHeader(204)
					case "file/osdownload":
						send(bhpanParams{"authrequest": []string{"GET", host + "/data"}})
					case "file/delete":
						recycled = true
					case "recycle/delete":
						recycled = false
						data = nil
						purged++
					default:
						t.Errorf("unexpected path %s", path)
						w.WriteHeader(400)
					}
					return
				}
				checksum := func(b []byte) {
					w.Header().Set("x-cos-hash-crc64ecma", fmt.Sprint(crc64.Checksum(b, crc64.MakeTable(crc64.ECMA))))
				}
				w.Header().Set("ETag", `"ok"`)
				switch r.Method {
				case "HEAD":
					if path == "/" || path == "/bucket" || path == "/bucket/" {
						return
					}
					if data == nil {
						w.WriteHeader(404)
						return
					}
					w.Header().Set("Content-Length", fmt.Sprint(len(data)))
				case "POST":
					if q.Has("uploads") {
						_, _ = io.WriteString(w, "<InitiateMultipartUploadResult><UploadId>up</UploadId></InitiateMultipartUploadResult>")
						return
					}
					checksum(data)
					_, _ = io.WriteString(w, "<CompleteMultipartUploadResult><ETag>ok</ETag></CompleteMultipartUploadResult>")
				case "PUT":
					b, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					checksum(b)
					if q.Has("partNumber") {
						parts++
						n := 0
						_, _ = fmt.Sscan(q.Get("partNumber"), &n)
						offset := (n - 1) << 23
						if len(data) < offset+len(b) {
							data = append(data, make([]byte, offset+len(b)-len(data))...)
						}
						copy(data[offset:], b)
					} else if kind == "bhpan" {
						data = append(data, b...)
					} else {
						data = b
					}
				case "GET":
					if data == nil {
						w.WriteHeader(404)
						return
					}
					if r.Header.Get("Range") == "bytes=1-3" {
						w.Header().Set("Content-Range", fmt.Sprintf("bytes 1-3/%d", len(data)))
						w.WriteHeader(206)
						_, _ = w.Write(data[1:4])
						return
					}
					_, _ = w.Write(data)
				case "DELETE":
					data = nil
					w.WriteHeader(204)
				}
			}))
			defer server.Close()
			host = server.URL
			var d Driver = local{t.TempDir()}
			switch kind {
			case "cos":
				u, _ := url.Parse(host)
				d = newCOS(u, "test", "secret")
			case "s3":
				for k, v := range map[string]string{"BUCKET": "bucket", "REGION": "us-east-1", "ENDPOINT": host, "PATH_STYLE": "true", "ACCESS_KEY": "test", "SECRET_KEY": "secret"} {
					t.Setenv("STUHELPER_STORAGE_"+k, v)
				}
				d = newS3(env)
			case "bhpan":
				var err error
				d, err = newBHpan(bhpanConfig{cloud: host, root: "root", token: "test", allowLoopbackForTest: true})
				if err != nil {
					t.Fatal(err)
				}
			}
			ctx := t.Context()
			if _, err := d.Stat(ctx, "../bad"); !errors.Is(err, ErrKey) {
				t.Fatal(err)
			}
			if _, err := d.Stat(ctx, key); !errors.Is(err, ErrNotFound) {
				t.Fatal(err)
			}
			if err := d.HealthCheck(ctx); err != nil {
				t.Fatal(err)
			}
			for _, size := range []int{25, 17 << 20} {
				f, err := os.CreateTemp(t.TempDir(), "src")
				if err != nil {
					t.Fatal(err)
				}
				content := bytes.Repeat([]byte("abcd"), size/4+1)[:size]
				if _, err = f.Write(content); err != nil {
					t.Fatal(err)
				}
				if err = d.Put(ctx, key, f); err != nil {
					t.Fatal(size, err)
				}
				_ = f.Close()
				if n, err := d.Stat(ctx, key); err != nil || n != int64(size) {
					t.Fatal(n, err)
				}
				r, err := d.OpenRange(ctx, key, 1, 3)
				if err != nil {
					t.Fatal(err)
				}
				b, err := io.ReadAll(r)
				_ = r.Close()
				if err != nil || string(b) != "bcd" {
					t.Fatal(err, len(b))
				}
				r, err = d.Open(ctx, key)
				if err != nil {
					t.Fatal(err)
				}
				n, err := io.Copy(io.Discard, r)
				_ = r.Close()
				if n != int64(size) || err != nil {
					t.Fatal(n, err)
				}
				if err = d.Delete(ctx, key); err != nil {
					t.Fatal(err)
				}
				if _, err = d.Stat(ctx, key); !errors.Is(err, ErrNotFound) {
					t.Fatal(err)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if kind != "local" && parts < 2 || kind == "bhpan" && purged != 2 {
				t.Fatal(parts, purged)
			}
		})
	}
}

func requireFailure(t *testing.T, err error, driver, reason string, status int) {
	t.Helper()
	var d *failure
	if !errors.Is(err, ErrStorage) || !errors.As(err, &d) || d.driver != driver || d.reason != reason || d.status != status || d.op == "" || len(d.LogAttrs()) != 4 {
		t.Fatalf("unexpected storage failure: %#v", err)
	}
}

func TestStorageConfig(t *testing.T) {
	for _, k := range []string{"TOKEN", "ROOT_ID", "BUCKET", "REGION", "ACCESS_KEY", "SECRET_KEY", "ENDPOINT", "DATA_ORIGINS"} {
		t.Setenv("STUHELPER_STORAGE_"+k, "")
	}
	for _, kind := range []string{"unknown", "s3", "cos", "bhpan"} {
		t.Setenv("STUHELPER_STORAGE_DRIVER", kind)
		if New().Validate() == nil {
			t.Fatal(kind)
		}
	}
	t.Setenv("STUHELPER_STORAGE_TOKEN", "fixture")
	t.Setenv("STUHELPER_STORAGE_ROOT_ID", "root")
	for _, endpoint := range []string{"http://blocked.invalid", "https://user@blocked.invalid", "https://blocked.invalid?secret=x", "https://blocked.invalid/#fragment"} {
		t.Setenv("STUHELPER_STORAGE_ENDPOINT", endpoint)
		if New().Validate() == nil {
			t.Fatal(endpoint)
		}
	}
	t.Setenv("STUHELPER_STORAGE_ENDPOINT", "https://storage.invalid")
	if e := New(); e.Validate() != nil || e.Kind() != "bhpan" {
		t.Fatal(e.Validate())
	}
}

func TestLocalConfinementAndExpiry(t *testing.T) {
	ctx := t.Context()
	base, outside := t.TempDir(), t.TempDir()
	t.Setenv("STUHELPER_STORAGE_DRIVER", "local")
	t.Setenv("STUHELPER_STORAGE_ROOT", base)
	e := New()
	if err := os.MkdirAll(filepath.Join(base, "blobs/ab"), 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(outside, "private")
	if err := os.WriteFile(target, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(base, key)); err != nil {
		t.Fatal(err)
	}
	if r, err := e.Open(ctx, key); err == nil {
		_ = r.Close()
		t.Fatal("symlink escaped root")
	} else {
		requireFailure(t, err, "local", "io_failed", 0)
	}
	tmp := filepath.Join(base, key+".tmp")
	fresh := filepath.Join(base, strings.Replace(key, "001", "002", 1)+".tmp")
	for _, path := range []string{tmp, fresh} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-3 * time.Hour)
	if err := os.Chtimes(tmp, old, old); err != nil {
		t.Fatal(err)
	}
	if err := e.CleanTemps(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tmp); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for _, path := range []string{fresh, target} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBHpanTrustBoundary(t *testing.T) {
	var calls atomic.Int32
	var grantAuth []string
	var mu sync.Mutex
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/efast/v1/dir/list":
			var req struct{ DocID string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			d := bhpanDir{Dirs: []bhpanEntry{}, Files: []bhpanEntry{}}
			if req.DocID == "root" {
				d.Dirs = []bhpanEntry{{ID: "shard", Name: "ab"}}
			} else {
				d.Files = []bhpanEntry{{ID: "obj", Name: key[9:], Size: 10}}
			}
			_ = json.NewEncoder(w).Encode(d)
			return
		case "/api/efast/v1/file/osdownload":
			mu.Lock()
			g := grantAuth
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(bhpanParams{"authrequest": g})
			return
		}
		calls.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("control credential propagated")
		}
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/secret", http.StatusTemporaryRedirect)
			return
		}
		if r.URL.Path == "/secret" {
			t.Error("followed redirect")
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	b, err := newBHpan(bhpanConfig{
		cloud:                server.URL,
		root:                 "root",
		token:                "secret",
		origins:              []string{server.URL},
		transport:            server.Client().Transport,
		allowLoopbackForTest: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for _, grant := range [][]string{
		{"GET", "http://127.0.0.1/private"}, {"GET", "https://untrusted.invalid/data"},
		{"GET", strings.Replace(server.URL, "https://", "https://user@", 1)},
		{"GET", server.URL + "#fragment"}, {"GET", server.URL, "Authorization: secret"},
		{"PUT", server.URL, "Cookie: value"}, {"PUT", server.URL, "Host: secret"}, {"PUT", server.URL, "X-Forwarded-For: address"},
	} {
		_, _, verr := b.client.ValidateDataGrant(grant[0], grant)
		if !errors.Is(verr, bhpanadapter.ErrDestination) {
			t.Fatalf("expected ErrDestination for %v, got %v", grant, verr)
		}
		requireFailure(t, mapBHpanError("grant", verr), "bhpan", "invalid_grant", 0)
	}
	if calls.Load() != 0 {
		t.Fatal("unexpected data request")
	}
	mu.Lock()
	grantAuth = []string{"GET", server.URL + "/data"}
	mu.Unlock()
	rc, err := b.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	_ = rc.Close()

	mu.Lock()
	grantAuth = []string{"GET", server.URL + "/redirect"}
	mu.Unlock()
	_, err = b.Open(ctx, key)
	requireFailure(t, err, "bhpan", "upstream_error", 307)

	mu.Lock()
	grantAuth = []string{"GET", server.URL + "/data"}
	mu.Unlock()
	_, err = b.OpenRange(ctx, key, 1, 2)
	requireFailure(t, err, "bhpan", "range_mismatch", 200)
	if calls.Load() != 3 {
		t.Fatal(calls.Load())
	}
}

func TestBHpanPagingAndCache(t *testing.T) {
	var roots, files atomic.Int32
	var stale atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			DocID        string
			Start, Limit int
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Limit != 100 {
			t.Error(req, err)
		}
		d := bhpanDir{Dirs: []bhpanEntry{}, Files: []bhpanEntry{}}
		switch req.DocID {
		case "root":
			roots.Add(1)
			d.Dirs = []bhpanEntry{{ID: "shard", Name: "ab"}}
		case "shard":
			files.Add(1)
			if stale.Swap(false) {
				http.Error(w, "sensitive", http.StatusForbidden)
				return
			}
			switch req.Start {
			case 0:
				for i := range req.Limit {
					d.Files = append(d.Files, bhpanEntry{ID: fmt.Sprint(i), Name: "not-target"})
				}
			case req.Limit:
				d.Files = []bhpanEntry{{ID: "object", Name: key[9:], Size: 42}}
			default:
				t.Error(req)
			}
		default:
			t.Error(req)
		}
		_ = json.NewEncoder(w).Encode(d)
	}))
	defer server.Close()
	b, err := newBHpan(bhpanConfig{cloud: server.URL, root: "root", token: "tok", allowLoopbackForTest: true})
	if err != nil {
		t.Fatal(err)
	}
	check := func() {
		if size, err := b.Stat(t.Context(), key); size != 42 || err != nil {
			t.Fatal(size, err)
		}
	}
	check()
	check()
	if roots.Load() != 1 || files.Load() != 4 {
		t.Fatal(roots.Load(), files.Load())
	}
	stale.Store(true)
	_, err = b.Stat(t.Context(), key)
	requireFailure(t, err, "bhpan", "auth_failed", 403)
	check()
	if roots.Load() != 2 {
		t.Fatal("stale shard retained")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = b.Stat(ctx, key)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	requireFailure(t, err, "bhpan", "canceled", 0)
	timeout, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer stop()
	_, err = b.Stat(timeout, key)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	requireFailure(t, err, "bhpan", "timeout", 0)
}

func TestBHpanMalformedCompletion(t *testing.T) {
	var host string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/efast/v1/dir/list":
			_ = json.NewEncoder(w).Encode(bhpanDir{Dirs: []bhpanEntry{{ID: "shard", Name: "ab"}}, Files: []bhpanEntry{}})
		case "/api/efast/v1/file/osinitmultiupload":
			_ = json.NewEncoder(w).Encode(bhpanParams{"docid": "obj", "rev": "v", "uploadid": "up"})
		case "/api/efast/v1/file/osuploadpart":
			var in bhpanParams
			_ = json.NewDecoder(r.Body).Decode(&in)
			i, _, _ := strings.Cut(in["parts"].(string), "-")
			_ = json.NewEncoder(w).Encode(bhpanParams{"authrequests": bhpanParams{i: []string{"PUT", host + "/part"}}})
		case "/part":
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("ETag", `"etag"`)
			w.WriteHeader(200)
		case "/api/efast/v1/file/oscompleteupload":
			m := multipart.NewWriter(w)
			w.Header().Set("Content-Type", m.FormDataContentType())
			_ = m.WriteField("xml", "<x/>")
			_ = m.WriteField("grant", fmt.Sprintf(`{"authrequest":["POST","%s/data"]}`, host))
			_ = m.Close()
		case "/data":
			_, _ = io.WriteString(w, "<CompleteMultipartUploadResult>")
		}
	}))
	defer server.Close()
	host = server.URL
	b, err := newBHpan(bhpanConfig{cloud: host, root: "root", token: "tok", allowLoopbackForTest: true})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(t.TempDir(), "big")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := f.Truncate(17 << 20); err != nil {
		t.Fatal(err)
	}
	requireFailure(t, b.Put(t.Context(), key, f), "bhpan", "malformed_response", 200)
}

func TestS3MultipartAbortAndStatus(t *testing.T) {
	var aborted atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "POST":
			_, _ = io.WriteString(w, "<InitiateMultipartUploadResult><UploadId>fixture</UploadId></InitiateMultipartUploadResult>")
		case "DELETE":
			if r.URL.Query().Get("uploadId") != "fixture" {
				t.Error("wrong upload")
			}
			aborted.Add(1)
			w.WriteHeader(204)
		default:
			_, _ = io.Copy(io.Discard, r.Body)
			http.Error(w, "secret", http.StatusForbidden)
		}
	}))
	defer server.Close()
	for k, v := range map[string]string{"DRIVER": "s3", "BUCKET": "bucket", "REGION": "us-east-1", "ENDPOINT": server.URL, "PATH_STYLE": "true", "ACCESS_KEY": "test", "SECRET_KEY": "secret"} {
		t.Setenv("STUHELPER_STORAGE_"+k, v)
	}
	s := New()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	_, err := s.Stat(t.Context(), key)
	requireFailure(t, err, "s3", "auth_failed", 403)
	f, err := os.CreateTemp(t.TempDir(), "upload")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err = f.Truncate((8 << 20) + 1); err != nil {
		t.Fatal(err)
	}
	requireFailure(t, s.Put(t.Context(), key, f), "s3", "auth_failed", 403)
	if aborted.Load() != 1 {
		t.Fatal("expected abort")
	}
}

func TestReadDrivers(t *testing.T) {
	set := func(k, v string) { t.Setenv("STUHELPER_STORAGE_"+k, v) }
	root := t.TempDir()
	set("ROOT", root)
	set("DRIVER", "s3")
	for k, v := range map[string]string{"S3_BUCKET": "test", "S3_REGION": "test", "S3_ENDPOINT": "https://objects.invalid", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "b", "S3_PATH_STYLE": "true", "COS_ENDPOINT": "https://cos.invalid", "COS_ACCESS_KEY": "a", "COS_SECRET_KEY": "b", "BHPAN_TOKEN": "token", "BHPAN_ENDPOINT": "https://pan.invalid", "BHPAN_ROOT_ID": "root", "BHPAN_DATA_ORIGINS": "https://data.invalid"} {
		set(k, v)
	}
	set("READ_DRIVERS", "local, cos\tbhpan")
	e := New()
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	if d, ok := e.ForDriver("s3"); !ok || d != e.Driver {
		t.Fatal("primary")
	}
	if d, ok := e.ForDriver("missing"); ok || d != nil {
		t.Fatal("missing")
	}
	for _, kind := range []string{"local", "bhpan", "cos"} {
		d, ok := e.ForDriver(kind)
		if !ok || d.Kind() != kind || !errors.Is(d.Delete(t.Context(), key), ErrStorage) || !errors.Is(d.Put(t.Context(), key, nil), ErrStorage) {
			t.Fatal(kind)
		}
	}
	if e.readers["local"].(readOnly).Driver.(local).root != root {
		t.Fatal("root fallback")
	}
	override := t.TempDir()
	set("LOCAL_ROOT", override)
	if New().readers["local"].(readOnly).Driver.(local).root != override {
		t.Fatal("local override")
	}
	for _, bad := range []string{"unknown", "s3", "local,local", "cos bhpan cos"} {
		set("READ_DRIVERS", bad)
		if New().Validate() == nil {
			t.Fatal(bad)
		}
	}
	set("READ_DRIVERS", "bhpan,cos")
	set("TOKEN", "unprefixed")
	t.Run("BHPAN_TOKEN_unset", func(t *testing.T) {
		t.Setenv("STUHELPER_STORAGE_BHPAN_TOKEN", "")
		if err := os.Unsetenv("STUHELPER_STORAGE_BHPAN_TOKEN"); err != nil {
			t.Fatal(err)
		}
		if New().Validate() == nil {
			t.Fatal("unset BHPAN_TOKEN fell back to shared TOKEN")
		}
	})
	for k, v := range map[string]string{"BHPAN_TOKEN": "", "COS_ENDPOINT": "http://blocked.invalid", "BHPAN_DATA_ORIGINS": "http://blocked.invalid", "COS_ACCESS_KEY": "", "S3_PATH_STYLE": "invalid"} {
		t.Run(k, func(t *testing.T) {
			t.Setenv("STUHELPER_STORAGE_"+k, v)
			if New().Validate() == nil {
				t.Fatal(k)
			}
		})
	}
}

func TestLocalPrimaryCloudReaderIsolation(t *testing.T) {
	set := func(k, v string) { t.Setenv("STUHELPER_STORAGE_"+k, v) }
	set("DRIVER", "local")
	set("S3_BUCKET", "test")
	set("S3_REGION", "test")
	set("ENDPOINT", "https://cos.invalid")
	set("ACCESS_KEY", "cos-id")
	set("SECRET_KEY", "cos-secret")
	set("READ_DRIVERS", "cos")
	if err := New().Validate(); err != nil {
		t.Fatal(err)
	}
	set("READ_DRIVERS", "s3,cos")
	if New().Validate() == nil {
		t.Fatal("two cloud readers inherited shared credentials")
	}
	set("S3_ACCESS_KEY", "s3-id")
	set("S3_SECRET_KEY", "s3-secret")
	set("COS_ACCESS_KEY", "cos-id")
	set("COS_SECRET_KEY", "cos-secret")
	if New().Validate() == nil {
		t.Fatal("COS inherited the shared endpoint")
	}
	set("COS_ENDPOINT", "https://cos.invalid")
	if err := New().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestStagingTempLeaseAndExpiry(t *testing.T) {
	e := NewAt(t.TempDir())
	if err := os.MkdirAll(e.Staging(), 0700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-4 * time.Hour)
	active, err := CreateStagingTemp(e.Staging(), "rep-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = active.Close() }()
	if err = os.Chtimes(active.Name(), old, old); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"avatar-123", "rep-456", "other-123", "00000000-0000-0000-0000-000000000000", "wiki-222"} {
		file := filepath.Join(e.Staging(), name)
		if err = os.WriteFile(file, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		if name != "wiki-222" {
			if err = os.Chtimes(file, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	for range 2 {
		if err = e.CleanTemps(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"avatar-123", "rep-456"} {
		if _, err = os.Stat(filepath.Join(e.Staging(), name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(name, err)
		}
	}
	for _, name := range []string{filepath.Base(active.Name()), "other-123", "00000000-0000-0000-0000-000000000000", "wiki-222"} {
		if _, err = os.Stat(filepath.Join(e.Staging(), name)); err != nil {
			t.Fatal(name, err)
		}
	}
	if err = active.Close(); err != nil {
		t.Fatal(err)
	}
	if err = e.CleanTemps(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(active.Name()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestBHpanRefreshMissingDirectoryOnly(t *testing.T) {
	var roots atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ DocID string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		d := bhpanDir{Dirs: []bhpanEntry{}, Files: []bhpanEntry{}}
		switch in.DocID {
		case "root":
			roots.Add(1)
			d.Dirs = []bhpanEntry{{ID: "new", Name: "ab"}}
		case "old":
			http.NotFound(w, r)
			return
		case "new":
			d.Files = []bhpanEntry{{ID: "target", Name: key[9:], Size: 7}}
		default:
			t.Error(in.DocID)
		}
		_ = json.NewEncoder(w).Encode(d)
	}))
	defer server.Close()
	store, err := newBHpan(bhpanConfig{cloud: server.URL, root: "root", token: "fixture", allowLoopbackForTest: true})
	if err != nil {
		t.Fatal(err)
	}
	store.shards.Store("ab", "old")
	if size, err := store.Stat(t.Context(), key); err != nil || size != 7 {
		t.Fatal(size, err)
	}
	for range 2 {
		if _, err := store.Stat(t.Context(), "blobs/ab/10000000-0000-4000-8000-000000000002"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	if roots.Load() != 1 {
		t.Fatal(roots.Load())
	}
}
