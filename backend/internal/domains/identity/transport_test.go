package identity

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestFailoverRetryBoundaries(t *testing.T) {
	for _, method := range []string{"GET", "HEAD", "OPTIONS", "POST", "PATCH", "PUT", "DELETE", "GET-body"} {
		origin, _ := url.Parse("https://id.example")
		tr := &upstreamTransport{issuer: origin}
		var calls [3]int
		for i := range 3 {
			target, _ := url.Parse([]string{"http://127.0.0.1", "https://10.0.0.1", "https://id.example"}[i])
			tr.routes = append(tr.routes, upstreamRoute{target, testTransport(func(r *http.Request) (*http.Response, error) {
				if r.Host != "id.example" {
					t.Fatal("lost origin")
				}
				if r.URL.Path != "/.well-known/openid-configuration" {
					calls[i]++
					if i < 2 {
						return nil, errors.New("offline")
					}
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"issuer":"https://id.example"}`))}, nil
			})})
		}
		r, _ := http.NewRequestWithContext(t.Context(), strings.TrimSuffix(method, "-body"), "https://id.example/path", nil)
		if method == "GET-body" {
			r.Body = io.NopCloser(strings.NewReader("x"))
		}
		for range 3 {
			_, _ = tr.RoundTrip(r)
		}
		safe := method == "GET" || method == "HEAD" || method == "OPTIONS"
		if tr.current != 1 || calls[0] != 3 || safe != (calls[1] == 1) {
			t.Fatal(method, calls)
		}
		for range 3 {
			_, _ = tr.RoundTrip(r.WithContext(SelectedRouteOnly(r.Context())))
		}
		if tr.current != 1 {
			t.Fatal("selected-only probed")
		}
		for range 3 {
			if res, e := tr.RoundTrip(r); e == nil {
				_ = res.Body.Close()
			}
		}
		if tr.current != 2 || !safe && calls[2] != 0 {
			t.Fatal(method, calls)
		}
	}
}

func TestSessionCipherBinding(t *testing.T) {
	box, err := sessionCipher(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	o := oidcClient{box: box}
	original := upstreamTokens{Refresh: "refresh", ID: "id", Access: "access"}
	sealed, err := o.seal("grant", "user", original)
	if err != nil {
		t.Fatal(err)
	}
	if got, e := o.open("grant", "user", sealed); e != nil || got != original {
		t.Fatal("bad round trip")
	}
	if _, e := o.open("grant", "other", sealed); e == nil {
		t.Fatal("wrong user")
	}
	if _, e := o.open("other", "user", sealed); e == nil {
		t.Fatal("wrong grant")
	}
}

func TestTransportTrailingSlashIssuerProbe(t *testing.T) {
	origin, _ := url.Parse("https://id.example/")
	target, _ := url.Parse("https://id.example")
	var probed string
	tr := &upstreamTransport{issuer: origin, routes: []upstreamRoute{{target, testTransport(func(r *http.Request) (*http.Response, error) {
		probed = r.URL.Path
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"issuer":"https://id.example/"}`))}, nil
	})}}}
	if !tr.Reselect(t.Context()) || probed != "/.well-known/openid-configuration" {
		t.Fatalf("unexpected probe path %q", probed)
	}
}
