package bhpan

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"code.dny.dev/ssrf"
)

const (
	defaultCloudURL = "https://bhpan.buaa.edu.cn"
	metadataLimit   = 8 << 20
)

// Config configures a BHpan/AnyShare client. User passwords are supplied only
// to LoginLocal and are never retained in Config or Client state.
type Config struct {
	CloudURL             string
	BearerToken          string
	DataOrigins          []string
	LocalPublicKeyPEM    string
	Timeout              time.Duration
	Transport            http.RoundTripper
	AllowLoopbackForTest bool
}

// Client speaks the AnyShare/BHpan control-plane and signed data-plane protocol.
// Data requests never inherit the control-plane bearer token or follow redirects.
type Client struct {
	mu                   sync.RWMutex
	cloud                string
	bearerOnly           bool
	allowLoopbackForTest bool
	client               *http.Client
	transport            http.RoundTripper
	timeout              time.Duration
	origins              map[string]bool
	localKey             *rsa.PublicKey
	token                string
}

// NewBearerClient builds a client authenticated by a fixed operator bearer token.
func NewBearerClient(cfg Config) (*Client, error) {
	if !textOK(cfg.BearerToken) {
		return nil, ErrInput
	}
	c, err := newClient(cfg, true)
	if err != nil {
		return nil, err
	}
	c.token = cfg.BearerToken
	return c, nil
}

// NewSessionClient builds a session-authenticated client for LoginLocal and RefreshSession.
func NewSessionClient(cfg Config) (*Client, error) {
	return newClient(cfg, false)
}

func newClient(cfg Config, bearerOnly bool) (*Client, error) {
	if cfg.CloudURL == "" {
		cfg.CloudURL = defaultCloudURL
	}
	cloud, err := parseOrigin(cfg.CloudURL, cfg.AllowLoopbackForTest)
	if err != nil {
		return nil, err
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.Timeout < 0 {
		return nil, ErrInput
	}
	var localKey *rsa.PublicKey
	if !bearerOnly {
		localKey, err = resolveLocalPublicKey(cfg.LocalPublicKeyPEM)
		if err != nil {
			return nil, err
		}
	}
	transport := cfg.Transport
	if transport == nil {
		transport = defaultTransport(cfg.AllowLoopbackForTest)
	}
	c := &Client{
		cloud:                cloud,
		bearerOnly:           bearerOnly,
		allowLoopbackForTest: cfg.AllowLoopbackForTest,
		timeout:              cfg.Timeout,
		transport:            transport,
		origins:              map[string]bool{cloud: true},
		localKey:             localKey,
	}
	for _, raw := range cfg.DataOrigins {
		origin, err := parseOrigin(raw, cfg.AllowLoopbackForTest)
		if err != nil {
			return nil, err
		}
		c.origins[origin] = true
	}
	c.reset()
	return c, nil
}

func defaultTransport(allowLoopback bool) http.RoundTripper {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	if !allowLoopback {
		guardian := ssrf.New(ssrf.WithAnyPort())
		dialer.Control = guardian.Safe
	}
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.DialContext = dialer.DialContext
	base.TLSHandshakeTimeout = 10 * time.Second
	base.ResponseHeaderTimeout = 30 * time.Second
	return base
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") || host == "::1" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

func parseOrigin(raw string, allowLoopback bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", ErrInput
	}
	if u.Scheme != "https" {
		if !allowLoopback || u.Scheme != "http" || !isLoopbackHost(u.Hostname()) {
			return "", ErrInput
		}
	}
	return originOf(u), nil
}

func originOf(u *url.URL) string {
	host := strings.ToLower(u.Host)
	if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") {
		host = strings.ToLower(u.Hostname())
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
	}
	return u.Scheme + "://" + host
}

func (c *Client) reset() {
	var jar http.CookieJar
	if !c.bearerOnly {
		jar, _ = cookiejar.New(nil)
		c.token = ""
	}
	c.client = &http.Client{
		Transport: c.transport,
		Timeout:   c.timeout,
		Jar:       jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if c.bearerOnly {
				return http.ErrUseLastResponse
			}
			if len(via) >= 10 {
				return ErrProtocol
			}
			if req.URL.User != nil || req.URL.Fragment != "" {
				return ErrDestination
			}
			if originOf(req.URL) != c.cloud {
				return ErrDestination
			}
			return nil
		},
	}
}

// Close clears any session token and cookies held by the client.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = ""
	c.reset()
}

func successfulStatus(status int) bool { return status >= 200 && status < 300 }

func readResponseBody(ctx context.Context, op string, status int, r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, metadataLimit+1))
	if cerr := ctx.Err(); cerr != nil {
		return nil, &Error{Operation: op, Status: status, Kind: cerr}
	}
	if (err != nil || len(b) > metadataLimit) && !successfulStatus(status) {
		return nil, nil
	}
	if err != nil {
		return nil, &Error{Operation: op, Status: status, Kind: ErrUnavailable}
	}
	if len(b) > metadataLimit {
		return nil, &Error{Operation: op, Status: status, Kind: ErrProtocol}
	}
	return b, nil
}

func request(ctx context.Context, hc *http.Client, operation, method, target, contentType, token string, body io.Reader) ([]byte, http.Header, *url.URL, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, nil, nil, 0, &Error{Operation: operation, Status: 0, Kind: ErrInput}
	}
	req.Header.Set("User-Agent", "StuHelper-BHpan/1.0")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := hc.Do(req)
	if err != nil {
		kind := ErrUnavailable
		if ctx.Err() != nil {
			kind = ctx.Err()
		} else if errors.Is(err, ErrDestination) {
			kind = ErrDestination
		} else if errors.Is(err, ErrProtocol) {
			kind = ErrProtocol
		} else if isSSRFError(err) {
			kind = ErrDestination
		}
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		return nil, nil, nil, status, &Error{Operation: operation, Status: status, Kind: kind}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := readResponseBody(ctx, operation, resp.StatusCode, resp.Body)
	if err != nil {
		return nil, nil, nil, resp.StatusCode, err
	}
	return data, resp.Header, resp.Request.URL, resp.StatusCode, nil
}

func isSSRFError(err error) bool {
	return errors.Is(err, ssrf.ErrProhibitedIP) ||
		errors.Is(err, ssrf.ErrProhibitedNetwork) ||
		errors.Is(err, ssrf.ErrProhibitedPort) ||
		errors.Is(err, ssrf.ErrInvalidHostPort)
}

func responseError(op string, status int, headers http.Header, body []byte) error {
	if successfulStatus(status) {
		return nil
	}
	return providerFailure(op, status, headers, body)
}

func providerFailure(op string, status int, headers http.Header, body []byte) *Error {
	kind := ErrUnavailable
	switch status {
	case http.StatusUnauthorized:
		kind = ErrSession
	case http.StatusForbidden:
		kind = ErrPermission
	case http.StatusNotFound:
		kind = ErrNotFound
	case http.StatusConflict:
		kind = ErrConflict
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		kind = ErrRejected
	}
	return &Error{
		Operation:    op,
		Status:       status,
		Kind:         kind,
		ProviderCode: extractProviderCode(body),
		RetryAfter:   parseRetryAfterAt(headers, time.Now()),
	}
}

func (c *Client) sessionClient(op string) (*http.Client, string, error) {
	c.mu.RLock()
	token := c.token
	var hc http.Client
	if c.client != nil {
		hc = *c.client
	}
	c.mu.RUnlock()
	if token == "" {
		return nil, "", &Error{Operation: op, Status: 0, Kind: ErrSession}
	}
	return &hc, token, nil
}

func (c *Client) api(ctx context.Context, op, method, path string, in, out any) error {
	hc, token, err := c.sessionClient(op)
	if err != nil {
		return err
	}
	return c.json(ctx, hc, token, op, method, path, in, out)
}

func (c *Client) json(ctx context.Context, hc *http.Client, token, op, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return ErrInput
		}
		body = bytes.NewReader(b)
	}
	local := *hc
	local.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	b, headers, _, status, err := request(ctx, &local, op, method, c.cloud+path, "application/json", token, body)
	if err != nil {
		return err
	}
	if err = responseError(op, status, headers, b); err != nil {
		return err
	}
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) > 0 {
		if !json.Valid(trimmed) || bytes.Equal(trimmed, []byte("false")) {
			return &Error{Operation: op, Status: status, Kind: ErrProtocol}
		}
		var envelope map[string]json.RawMessage
		if json.Unmarshal(trimmed, &envelope) == nil {
			for _, key := range []string{"code", "error_code", "error"} {
				value := bytes.TrimSpace(envelope[key])
				if len(value) > 0 && !bytes.Equal(value, []byte("0")) && !bytes.Equal(value, []byte("null")) && !bytes.Equal(value, []byte(`""`)) {
					return &Error{
						Operation:    op,
						Status:       status,
						Kind:         ErrRejected,
						ProviderCode: extractProviderCode(trimmed),
						RetryAfter:   parseRetryAfterAt(headers, time.Now()),
					}
				}
			}
		}
	}
	if out != nil {
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || json.Unmarshal(trimmed, out) != nil {
			return &Error{Operation: op, Status: status, Kind: ErrProtocol}
		}
	}
	return nil
}

func (c *Client) rawPost(ctx context.Context, op, path string, in any) (*http.Response, error) {
	hc, token, err := c.sessionClient(op)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(in)
	if err != nil {
		return nil, ErrInput
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cloud+path, bytes.NewReader(data))
	if err != nil {
		return nil, &Error{Operation: op, Status: 0, Kind: ErrInput}
	}
	req.Header.Set("User-Agent", "StuHelper-BHpan/1.0")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	local := *hc
	local.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := local.Do(req)
	if err != nil {
		kind := ErrUnavailable
		if ctx.Err() != nil {
			kind = ctx.Err()
		} else if isSSRFError(err) {
			kind = ErrDestination
		}
		return nil, &Error{Operation: op, Status: 0, Kind: kind}
	}
	if !successfulStatus(resp.StatusCode) {
		defer func() { _ = resp.Body.Close() }()
		body, _ := readResponseBody(ctx, op, resp.StatusCode, resp.Body)
		return nil, providerFailure(op, resp.StatusCode, resp.Header, body)
	}
	return resp, nil
}

func textOK(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= 4096 && !strings.ContainsAny(s, "\r\n\x00")
}

func nameOK(s string) bool {
	return textOK(s) && s != "." && s != ".." && !strings.ContainsAny(s, "/\\")
}
