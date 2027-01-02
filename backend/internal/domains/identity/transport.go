package identity

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type selectedRouteOnly struct{}

func SelectedRouteOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, selectedRouteOnly{}, true)
}

type upstreamRoute struct {
	target    *url.URL
	transport http.RoundTripper
}
type upstreamTransport struct {
	issuer                        *url.URL
	routes                        []upstreamRoute
	mu, probe                     sync.Mutex
	current, failures, generation int
	retry                         time.Time
}

func newTransport(ctx context.Context, issuer, raw string) (*upstreamTransport, error) {
	origin, err := url.Parse(issuer)
	if err != nil {
		return nil, err
	}
	var candidates []string
	if raw == "" {
		candidates = []string{origin.Scheme + "://" + origin.Host}
	} else if err = json.Unmarshal([]byte(raw), &candidates); err != nil || len(candidates) == 0 || len(candidates) > 3 {
		return nil, errors.New("invalid OIDC candidates")
	}
	t := &upstreamTransport{issuer: origin}
	for i, candidate := range candidates {
		u, e := url.Parse(candidate)
		if e != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" ||
			u.Scheme != "https" && (i != 0 || u.Scheme != "http" || !net.ParseIP(u.Hostname()).IsLoopback() && u.Hostname() != "localhost") {
			return nil, errors.New("unsafe OIDC candidate")
		}
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = nil
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: origin.Hostname()}
		t.routes = append(t.routes, upstreamRoute{u, tr})
	}
	if raw != "" && !t.Reselect(ctx) {
		return nil, errors.New("no healthy OIDC route")
	}
	return t, nil
}
func (t *upstreamTransport) send(r *http.Request, i int) (*http.Response, error) {
	route := t.routes[i]
	req := r.Clone(r.Context())
	req.Host = t.issuer.Host
	req.URL.Scheme = route.target.Scheme
	req.URL.Host = route.target.Host
	return route.transport.RoundTrip(req)
}
func (t *upstreamTransport) Reselect(ctx context.Context) bool {
	t.probe.Lock()
	defer t.probe.Unlock()
	return t.selectFrom(ctx, 0)
}
func (t *upstreamTransport) selectFrom(ctx context.Context, first int) bool {
	for i := first; i < len(t.routes); i++ {
		probe, cancel := context.WithTimeout(ctx, time.Second)
		req, _ := http.NewRequestWithContext(probe, http.MethodGet, strings.TrimRight(t.issuer.String(), "/")+"/.well-known/openid-configuration", nil)
		res, err := t.send(req, i)
		ok := false
		if err == nil {
			var info struct{ Issuer string }
			ok = res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(&info) == nil && info.Issuer == t.issuer.String()
			_ = res.Body.Close()
		}
		cancel()
		if ok {
			t.mu.Lock()
			t.current = i
			t.failures = 0
			t.generation++
			t.retry = time.Time{}
			t.mu.Unlock()
			return true
		}
	}
	t.mu.Lock()
	t.retry = time.Now().Add(5 * time.Second)
	t.mu.Unlock()
	return false
}
func (t *upstreamTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != t.issuer.Host || r.URL.Scheme != t.issuer.Scheme || r.URL.User != nil {
		return nil, errors.New("unexpected provider origin")
	}
	t.mu.Lock()
	i, gen := t.current, t.generation
	t.mu.Unlock()
	res, err := t.send(r, i)
	if r.Context().Value(selectedRouteOnly{}) != nil {
		return res, err
	}
	t.mu.Lock()
	if t.generation == gen {
		if err == nil {
			t.failures = 0
		} else if !errors.Is(r.Context().Err(), context.Canceled) {
			t.failures++
		}
	}
	advance := err != nil && t.failures >= 3 && gen == t.generation && time.Now().After(t.retry) && i+1 < len(t.routes) && !errors.Is(r.Context().Err(), context.Canceled)
	t.mu.Unlock()
	if !advance {
		return res, err
	}
	t.probe.Lock()
	t.mu.Lock()
	advance = gen == t.generation && time.Now().After(t.retry) && t.failures >= 3
	t.mu.Unlock()
	if advance {
		ctx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		t.selectFrom(ctx, i+1)
		stop()
	}
	t.mu.Lock()
	next := t.current
	t.mu.Unlock()
	t.probe.Unlock()
	if next != i && (r.Method == "GET" || r.Method == "HEAD" || r.Method == "OPTIONS") && (r.Body == nil || r.Body == http.NoBody) && r.Context().Err() == nil {
		return t.send(r, next)
	}
	return res, err
}
