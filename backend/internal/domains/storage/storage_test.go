package storage

import (
	"bytes"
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
	"strings"
	"sync"
	"testing"
)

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
					var in params
					_ = json.NewDecoder(r.Body).Decode(&in)
					send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
					switch path {
					case "dir/list", "recycle/list":
						d := directory{Dirs: []entry{}, Files: []entry{}}
						if path == "dir/list" && in["docid"] == "root" {
							d.Dirs = []entry{{ID: "shard", Name: "ab"}}
						} else if data != nil && recycled == (path == "recycle/list") {
							d.Files = []entry{{ID: "obj", Name: key[9:], Size: int64(len(data))}}
						}
						send(d)
					case "dir/create":
						send(entry{ID: "shard"})
					case "file/osbeginupload", "file/osinitmultiupload":
						send(params{"docid": "obj", "rev": "v", "uploadid": "up", "authrequest": []string{"PUT", host + "/data"}})
					case "file/osuploadpart":
						i, _, _ := strings.Cut(in["parts"].(string), "-")
						send(params{"authrequests": params{i: []string{"PUT", host + "/data"}}})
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
						send(params{"authrequest": []string{"GET", host + "/data"}})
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
				d = newS3()
			case "bhpan":
				d = &bhpan{cloud: host, root: "root", token: "test", http: client()}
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
