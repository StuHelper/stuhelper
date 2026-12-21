package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The operator supplies a dedicated AnyShare library and bearer token.
// Signed data requests never inherit the control-plane bearer or follow redirects.
type bhpan struct {
	shards             sync.Map
	cloud, root, token string
	origins            []string
	http               *http.Client
}
type entry struct {
	ID   string `json:"docid"`
	Name string
	Size int64
}
type directory struct{ Dirs, Files []entry }
type params map[string]any
type grant struct {
	Auth []string `json:"authrequest"`
}

func (*bhpan) Kind() string { return "bhpan" }
func (b *bhpan) request(ctx context.Context, path string, in params) (*http.Response, error) {
	data, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, "POST", b.cloud+"/api/efast/v1/"+path, bytes.NewReader(data))
	if err != nil {
		return nil, diagnose("bhpan", "grant", "invalid_grant", 0, ErrStorage)
	}
	r.Header.Set("Authorization", "Bearer "+b.token)
	r.Header.Set("Content-Type", "application/json")
	resp, err := b.http.Do(r)
	if err != nil {
		return nil, diagnose("bhpan", "request", "transport", 0, err)
	}
	if resp.StatusCode/100 != 2 {
		_ = resp.Body.Close()
		return nil, diagnose("bhpan", path, "upstream_error", resp.StatusCode, ErrStorage)
	}
	return resp, nil
}
func (b *bhpan) api(ctx context.Context, path string, in params, out any) error {
	r, err := b.request(ctx, path, in)
	if err != nil {
		return err
	}
	defer func() { _ = r.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(r.Body, (8<<20)+1))
	if err != nil {
		return diagnose("bhpan", path, "transport", r.StatusCode, err)
	}
	if len(data) > 8<<20 || out != nil && json.Unmarshal(data, out) != nil {
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	return nil
}
func (b *bhpan) data(ctx context.Context, method string, g []string, body io.Reader, n int64, span string) (*http.Response, error) {
	if len(g) < 2 || g[0] != method {
		return nil, diagnose("bhpan", "grant", "invalid_grant", 0, ErrStorage)
	}
	u, err := url.Parse(g[1])
	if err != nil || u.User != nil || u.Fragment != "" {
		return nil, diagnose("bhpan", "grant", "invalid_grant", 0, ErrStorage)
	}
	host := u.Scheme + "://" + u.Host
	if host != b.cloud && (!slices.Contains(b.origins, host) || u.Scheme != "https") {
		return nil, diagnose("bhpan", "grant", "invalid_grant", 0, ErrStorage)
	}
	r, err := http.NewRequestWithContext(ctx, method, g[1], body)
	if err != nil {
		return nil, diagnose("bhpan", "grant", "invalid_grant", 0, ErrStorage)
	}
	r.ContentLength = n
	for _, h := range g[2:] {
		k, v, ok := strings.Cut(h, ":")
		k = http.CanonicalHeaderKey(k)
		if !ok || !slices.Contains([]string{"Authorization", "Content-Type", "X-Amz-Date"}, k) || method == "GET" {
			return nil, diagnose("bhpan", "grant", "invalid_grant", 0, ErrStorage)
		}
		r.Header.Set(k, strings.TrimSpace(v))
	}
	if span != "" {
		r.Header.Set("Range", span)
	}
	resp, err := b.http.Do(r)
	if err != nil {
		return nil, diagnose("bhpan", "request", "transport", 0, err)
	}
	if resp.StatusCode/100 != 2 || span != "" && resp.StatusCode != 206 {
		_ = resp.Body.Close()
		reason := "upstream_error"
		if resp.StatusCode/100 == 2 {
			reason = "range_mismatch"
		}
		return nil, diagnose("bhpan", "data", reason, resp.StatusCode, ErrStorage)
	}
	return resp, nil
}

// Scan a page at a time. Stop on a match and reject a server ignoring offsets.
func (b *bhpan) lookup(ctx context.Context, id, name string, dir bool) (entry, error) {
	const limit = 100
	var previous string
	for start := 0; ; start += limit {
		var d directory
		if err := b.api(ctx, "dir/list", params{"docid": id, "by": "name", "sort": "asc", "start": start, "limit": limit}, &d); err != nil {
			return entry{}, err
		}
		if d.Files == nil || d.Dirs == nil {
			return entry{}, diagnose("bhpan", "dir/list", "malformed_response", 0, ErrStorage)
		}
		if name == "" {
			return entry{}, nil
		}
		entries := d.Files
		if dir {
			entries = d.Dirs
		}
		for _, v := range entries {
			if v.Name == name && v.ID != "" {
				return v, nil
			}
		}
		if len(d.Files)+len(d.Dirs) < limit {
			return entry{}, ErrNotFound
		}
		var first string
		if len(d.Dirs) > 0 {
			first = d.Dirs[0].ID
		} else {
			first = d.Files[0].ID
		}
		if first == previous {
			return entry{}, diagnose("bhpan", "dir/list", "malformed_response", 0, ErrStorage)
		}
		previous = first
	}
}
func (b *bhpan) HealthCheck(ctx context.Context) error {
	_, err := b.lookup(ctx, b.root, "", true)
	return err
}
func (b *bhpan) shard(ctx context.Context, k string, create bool) (string, error) {
	if !valid(k) {
		return "", ErrKey
	}
	name := k[6:8]
	if id, ok := b.shards.Load(name); ok {
		return id.(string), nil
	}
	v, err := b.lookup(ctx, b.root, name, true)
	if err == ErrNotFound && create {
		if err = b.api(ctx, "dir/create", params{"docid": b.root, "name": name, "ondup": 1}, &v); err != nil || v.ID == "" {
			// A different uploader may have created this shard in the meantime.
			other, lookupErr := b.lookup(ctx, b.root, name, true)
			if lookupErr != nil {
				if err != nil {
					return "", err
				}
				return "", lookupErr
			}
			v, err = other, nil
		}
	}
	if err != nil {
		return "", err
	}
	b.shards.Store(name, v.ID)
	return v.ID, nil
}
func (b *bhpan) find(ctx context.Context, k string) (entry, error) {
	id, err := b.shard(ctx, k, false)
	if err != nil {
		return entry{}, err
	}
	v, err := b.lookup(ctx, id, k[9:], false)
	if err != nil && err != ErrNotFound {
		b.shards.CompareAndDelete(k[6:8], id)
	}
	return v, err
}
func (b *bhpan) Stat(ctx context.Context, k string) (size int64, err error) {
	defer wrap(ctx, b.Kind(), "stat", &err)

	v, err := b.find(ctx, k)
	return v.Size, err
}
func (b *bhpan) Open(ctx context.Context, k string) (reader io.ReadCloser, err error) {
	defer wrap(ctx, b.Kind(), "open", &err)
	return b.read(ctx, k, "")
}
func (b *bhpan) OpenRange(ctx context.Context, k string, start, n int64) (reader io.ReadCloser, err error) {
	defer wrap(ctx, b.Kind(), "openrange", &err)

	if start < 0 || n < 1 {
		return nil, ErrKey
	}
	return b.read(ctx, k, fmt.Sprintf("bytes=%d-%d", start, start+n-1))
}
func (b *bhpan) read(ctx context.Context, k, span string) (io.ReadCloser, error) {
	f, err := b.find(ctx, k)
	if err != nil {
		return nil, err
	}
	var g grant
	if err = b.api(ctx, "file/osdownload", params{"docid": f.ID, "authtype": "QUERY_STRING"}, &g); err != nil {
		return nil, err
	}
	r, err := b.data(ctx, "GET", g.Auth, nil, 0, span)
	if err != nil {
		return nil, err
	}
	return checkRange(b.Kind(), r.Body, span, r.Header.Get("Content-Range"))
}
func (b *bhpan) Put(ctx context.Context, k string, src *os.File) (err error) {
	defer wrap(ctx, b.Kind(), "put", &err)

	id, err := b.shard(ctx, k, true)
	if err != nil {
		return err
	}
	stat, err := src.Stat()
	if err != nil {
		return err
	}
	n := stat.Size()
	var up struct {
		grant
		DocID, Rev, UploadID string
	}
	path := "file/osbeginupload"
	if n > 16<<20 {
		path = "file/osinitmultiupload"
	}
	if err = b.api(ctx, path, params{"docid": id, "name": k[9:], "length": n, "ondup": 1}, &up); err != nil {
		b.shards.CompareAndDelete(k[6:8], id)
		return err
	}
	if up.DocID == "" || up.Rev == "" {
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	in := params{"docid": up.DocID, "rev": up.Rev}
	if n <= 16<<20 {
		r, err := b.data(ctx, "PUT", up.Auth, io.NewSectionReader(src, 0, n), n, "")
		if err != nil {
			return err
		}
		_ = r.Body.Close()
	} else {
		if up.UploadID == "" {
			return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
		}
		parts := params{}
		args := params{"docid": up.DocID, "rev": up.Rev, "uploadid": up.UploadID}
		for offset := int64(0); offset < n; {
			i := strconv.Itoa(len(parts) + 1)
			size := min(n-offset, 8<<20)
			args["parts"] = i + "-" + i
			var reply struct{ AuthRequests map[string][]string }
			if err = b.api(ctx, "file/osuploadpart", args, &reply); err != nil {
				return err
			}
			r, err := b.data(ctx, "PUT", reply.AuthRequests[i], io.NewSectionReader(src, offset, size), size, "")
			if err != nil {
				return err
			}
			_ = r.Body.Close()
			tag := strings.Trim(r.Header.Get("ETag"), `"`)
			if tag == "" {
				return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
			}
			parts[i] = []any{tag, size}
			offset += size
		}
		delete(args, "parts")
		args["partinfo"] = parts
		if err = b.complete(ctx, args); err != nil {
			return err
		}
	}
	return b.api(ctx, "file/osendupload", in, nil)
}
func (b *bhpan) complete(ctx context.Context, in params) error {
	r, err := b.request(ctx, "file/oscompleteupload", in)
	if err != nil {
		return err
	}
	defer func() { _ = r.Body.Close() }()
	_, p, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || p["boundary"] == "" {
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	reader := multipart.NewReader(io.LimitReader(r.Body, 2<<20), p["boundary"])
	var g grant
	var payload []byte
	for range 2 {
		part, err := reader.NextPart()
		if err != nil {
			return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
		}
		data, err := io.ReadAll(part)
		if err != nil {
			return err
		}
		if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
			payload = data
		} else if json.Unmarshal(data, &g) != nil {
			return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
		}
	}
	if len(payload) == 0 {
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	resp, err := b.data(ctx, "POST", g.Auth, bytes.NewReader(payload), int64(len(payload)), "")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	var result struct {
		XMLName xml.Name `xml:"CompleteMultipartUploadResult"`
	}
	if xml.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&result) != nil {
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	return nil
}
func (b *bhpan) recycled(ctx context.Context, name string) (string, error) {
	for start := 0; start < 100000; start += 100 {
		var d directory
		if err := b.api(ctx, "recycle/list", params{"docid": b.root, "by": "time", "sort": "desc", "start": start, "limit": 100}, &d); err != nil {
			return "", err
		}
		if d.Files == nil || d.Dirs == nil {
			return "", ErrStorage
		}
		for _, f := range d.Files {
			if f.Name == name && f.ID != "" {
				return f.ID, nil
			}
		}
		if len(d.Files)+len(d.Dirs) < 100 {
			return "", nil
		}
	}
	return "", ErrStorage
}
func (b *bhpan) Delete(ctx context.Context, k string) (err error) {
	defer wrap(ctx, b.Kind(), "delete", &err)

	v, err := b.find(ctx, k)
	if err != nil && err != ErrNotFound {
		return err
	}
	if err == nil {
		if err = b.api(ctx, "file/delete", params{"docid": v.ID}, nil); err != nil {
			return err
		}
	}
	id, err := b.recycled(ctx, k[9:])
	if err != nil {
		return err
	}
	if id == "" {
		if v.ID == "" {
			return ErrNotFound
		}
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	if err = b.api(ctx, "recycle/delete", params{"docid": id}, nil); err != nil {
		return err
	}
	if left, err := b.recycled(ctx, k[9:]); err != nil {
		return err
	} else if left != "" {
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	if _, err = b.find(ctx, k); err != ErrNotFound {
		if err != nil {
			return err
		}
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	return nil
}
