package bhpan

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	singleUploadLimit = 16 << 20
	multipartPartSize = 8 << 20
)

// UploadResult identifies an uploaded file in AnyShare/BHpan.
type UploadResult struct {
	DocumentID string `json:"docid"`
	Revision   string `json:"rev"`
}

type authGrant struct {
	Auth []string `json:"authrequest"`
}

func (c *Client) trustedDataURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" {
		return ErrDestination
	}
	origin := originOf(u)
	if !c.origins[origin] {
		return ErrDestination
	}
	if u.Scheme != "https" && (!c.allowLoopbackForTest || u.Scheme != "http" || origin != c.cloud) {
		return ErrDestination
	}
	return nil
}

// DataRequest validates and executes a signed data-plane request. Exported as
// an internal helper method on Client via ValidateDataGrant + executeData.
func (c *Client) ValidateDataGrant(method string, g []string) (*url.URL, http.Header, error) {
	if len(g) < 2 || g[0] != method {
		return nil, nil, &Error{Operation: "grant", Status: 0, Kind: ErrDestination}
	}
	if method == http.MethodGet && len(g) != 2 {
		return nil, nil, &Error{Operation: "grant", Status: 0, Kind: ErrDestination}
	}
	if err := c.trustedDataURL(g[1]); err != nil {
		return nil, nil, &Error{Operation: "grant", Status: 0, Kind: ErrDestination}
	}
	u, err := url.Parse(g[1])
	if err != nil {
		return nil, nil, &Error{Operation: "grant", Status: 0, Kind: ErrDestination}
	}
	headers := make(http.Header)
	for _, h := range g[2:] {
		k, v, ok := strings.Cut(h, ":")
		k = http.CanonicalHeaderKey(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if !ok || v == "" || strings.ContainsAny(h, "\r\n\x00") || headers.Get(k) != "" {
			return nil, nil, &Error{Operation: "grant", Status: 0, Kind: ErrDestination}
		}
		switch k {
		case "Authorization", "Content-Type", "X-Amz-Date":
		default:
			return nil, nil, &Error{Operation: "grant", Status: 0, Kind: ErrDestination}
		}
		headers.Set(k, v)
	}
	return u, headers, nil
}

func (c *Client) executeData(ctx context.Context, method string, g []string, body io.Reader, size int64, span string) (*http.Response, error) {
	u, headers, err := c.ValidateDataGrant(method, g)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, &Error{Operation: "grant", Status: 0, Kind: ErrInput}
	}
	req.Header = headers
	if body != nil {
		req.ContentLength = size
	}
	if span != "" {
		req.Header.Set("Range", span)
	}
	// Never inherit control-plane cookies, bearer token, or fixed request timeout.
	hc := &http.Client{
		Transport: c.transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := hc.Do(req)
	if err != nil {
		kind := ErrUnavailable
		if ctx.Err() != nil {
			kind = ctx.Err()
		} else if isSSRFError(err) {
			kind = ErrDestination
		}
		return nil, &Error{Operation: "data", Status: 0, Kind: kind}
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		_ = resp.Body.Close()
		return nil, &Error{Operation: "data", Status: resp.StatusCode, Kind: ErrDestination}
	}
	if !successfulStatus(resp.StatusCode) {
		defer func() { _ = resp.Body.Close() }()
		errBody, _ := readResponseBody(ctx, "data", resp.StatusCode, resp.Body)
		return nil, providerFailure("data", resp.StatusCode, resp.Header, errBody)
	}
	if span != "" && resp.StatusCode != http.StatusPartialContent {
		_ = resp.Body.Close()
		return nil, &Error{Operation: "data", Status: resp.StatusCode, Kind: ErrProtocol}
	}
	return resp, nil
}

// Put uploads exactly size bytes from src into parentID under name, using single
// upload for <= 16 MiB and 8 MiB multipart upload for larger files.
func (c *Client) Put(ctx context.Context, parentID, name string, src io.ReadSeeker, size int64) (UploadResult, error) {
	if !textOK(parentID) || !nameOK(name) || src == nil || size < 0 {
		return UploadResult{}, ErrInput
	}
	var up struct {
		authGrant
		DocID    string `json:"docid"`
		Rev      string `json:"rev"`
		UploadID string `json:"uploadid"`
	}
	path := "/api/efast/v1/file/osbeginupload"
	op := "file/osbeginupload"
	if size > singleUploadLimit {
		path = "/api/efast/v1/file/osinitmultiupload"
		op = "file/osinitmultiupload"
	}
	if err := c.api(ctx, op, http.MethodPost, path, map[string]any{"docid": parentID, "name": name, "length": size, "ondup": 1}, &up); err != nil {
		return UploadResult{}, err
	}
	if !textOK(up.DocID) || !textOK(up.Rev) {
		return UploadResult{}, &Error{Operation: op, Status: 200, Kind: ErrProtocol}
	}
	if size <= singleUploadLimit {
		if _, err := src.Seek(0, io.SeekStart); err != nil {
			return UploadResult{}, err
		}
		resp, err := c.executeData(ctx, http.MethodPut, up.Auth, io.LimitReader(src, size), size, "")
		if err != nil {
			return UploadResult{}, err
		}
		_ = resp.Body.Close()
	} else {
		if !textOK(up.UploadID) {
			return UploadResult{}, &Error{Operation: op, Status: 200, Kind: ErrProtocol}
		}
		parts := map[string]any{}
		args := map[string]any{"docid": up.DocID, "rev": up.Rev, "uploadid": up.UploadID}
		for offset := int64(0); offset < size; {
			idx := strconv.Itoa(len(parts) + 1)
			partLen := min(size-offset, multipartPartSize)
			args["parts"] = idx + "-" + idx
			var reply struct {
				AuthRequests map[string][]string `json:"authrequests"`
			}
			if err := c.api(ctx, "file/osuploadpart", http.MethodPost, "/api/efast/v1/file/osuploadpart", args, &reply); err != nil {
				return UploadResult{}, err
			}
			if _, err := src.Seek(offset, io.SeekStart); err != nil {
				return UploadResult{}, err
			}
			resp, err := c.executeData(ctx, http.MethodPut, reply.AuthRequests[idx], io.LimitReader(src, partLen), partLen, "")
			if err != nil {
				return UploadResult{}, err
			}
			_ = resp.Body.Close()
			tag := strings.Trim(resp.Header.Get("ETag"), `"`)
			if tag == "" {
				return UploadResult{}, &Error{Operation: "file/osuploadpart", Status: 200, Kind: ErrProtocol}
			}
			parts[idx] = []any{tag, partLen}
			offset += partLen
		}
		delete(args, "parts")
		args["partinfo"] = parts
		if err := c.completeMultipart(ctx, args); err != nil {
			return UploadResult{}, err
		}
	}
	if err := c.api(ctx, "file/osendupload", http.MethodPost, "/api/efast/v1/file/osendupload", map[string]any{"docid": up.DocID, "rev": up.Rev}, nil); err != nil {
		return UploadResult{}, err
	}
	return UploadResult{DocumentID: up.DocID, Revision: up.Rev}, nil
}

func (c *Client) completeMultipart(ctx context.Context, in map[string]any) error {
	resp, err := c.rawPost(ctx, "file/oscompleteupload", "/api/efast/v1/file/oscompleteupload", in)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || params["boundary"] == "" {
		return &Error{Operation: "file/oscompleteupload", Status: resp.StatusCode, Kind: ErrProtocol}
	}
	reader := multipart.NewReader(io.LimitReader(resp.Body, 2<<20), params["boundary"])
	var g authGrant
	var payload []byte
	for range 2 {
		part, err := reader.NextPart()
		if err != nil {
			return &Error{Operation: "file/oscompleteupload", Status: resp.StatusCode, Kind: ErrProtocol}
		}
		data, err := io.ReadAll(part)
		if err != nil {
			return err
		}
		if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
			payload = data
		} else if json.Unmarshal(data, &g) != nil {
			return &Error{Operation: "file/oscompleteupload", Status: resp.StatusCode, Kind: ErrProtocol}
		}
	}
	if len(payload) == 0 {
		return &Error{Operation: "file/oscompleteupload", Status: resp.StatusCode, Kind: ErrProtocol}
	}
	doneResp, err := c.executeData(ctx, http.MethodPost, g.Auth, bytes.NewReader(payload), int64(len(payload)), "")
	if err != nil {
		return err
	}
	defer func() { _ = doneResp.Body.Close() }()
	var result struct {
		XMLName xml.Name `xml:"CompleteMultipartUploadResult"`
	}
	if xml.NewDecoder(io.LimitReader(doneResp.Body, 65536)).Decode(&result) != nil {
		return &Error{Operation: "file/oscompleteupload", Status: doneResp.StatusCode, Kind: ErrProtocol}
	}
	return nil
}

// Open opens a full streaming download for docID.
func (c *Client) Open(ctx context.Context, docID string) (io.ReadCloser, error) {
	if !textOK(docID) {
		return nil, ErrInput
	}
	var g authGrant
	if err := c.api(ctx, "file/osdownload", http.MethodPost, "/api/efast/v1/file/osdownload", map[string]any{"docid": docID, "authtype": "QUERY_STRING"}, &g); err != nil {
		return nil, err
	}
	resp, err := c.executeData(ctx, http.MethodGet, g.Auth, nil, 0, "")
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func parseNonNegativeInt64(raw string) (int64, bool) {
	if raw == "" || strings.HasPrefix(raw, "+") {
		return 0, false
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func verifyContentRange(raw string, offset, length int64) (int64, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) < 7 || !strings.EqualFold(raw[:6], "bytes ") {
		return 0, ErrProtocol
	}
	spec := strings.TrimSpace(raw[6:])
	span, totalStr, ok := strings.Cut(spec, "/")
	if !ok {
		return 0, ErrProtocol
	}
	startStr, endStr, ok := strings.Cut(span, "-")
	if !ok {
		return 0, ErrProtocol
	}
	start, okStart := parseNonNegativeInt64(startStr)
	end, okEnd := parseNonNegativeInt64(endStr)
	total, okTotal := parseNonNegativeInt64(totalStr)
	if !okStart || !okEnd || !okTotal || start != offset || end < start || total <= end {
		return 0, ErrProtocol
	}
	wantEnd := offset + length - 1
	if end != wantEnd {
		return 0, ErrProtocol
	}
	return length, nil
}

// OpenRange opens an exact byte range [offset, offset+length) for docID.
// The upstream response must return 206 Partial Content with a matching Content-Range.
func (c *Client) OpenRange(ctx context.Context, docID string, offset, length int64) (io.ReadCloser, error) {
	if !textOK(docID) || offset < 0 || length < 1 || offset > math.MaxInt64-(length-1) {
		return nil, ErrInput
	}
	span := fmt.Sprintf("bytes=%d-%d", offset, offset+length-1)
	var g authGrant
	if err := c.api(ctx, "file/osdownload", http.MethodPost, "/api/efast/v1/file/osdownload", map[string]any{"docid": docID, "authtype": "QUERY_STRING"}, &g); err != nil {
		return nil, err
	}
	resp, err := c.executeData(ctx, http.MethodGet, g.Auth, nil, 0, span)
	if err != nil {
		return nil, err
	}
	if _, err := verifyContentRange(resp.Header.Get("Content-Range"), offset, length); err != nil {
		_ = resp.Body.Close()
		return nil, &Error{Operation: "open_range", Status: resp.StatusCode, Kind: ErrProtocol}
	}
	return resp.Body, nil
}
