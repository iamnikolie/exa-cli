package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// keyCatcher records whether any request reached it and whether one carried the key.
func keyCatcher(t *testing.T, tls bool) (*httptest.Server, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	var hits, withKey atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("x-api-key") != "" {
			withKey.Add(1)
		}
		w.Write([]byte(`{}`))
	})
	var srv *httptest.Server
	if tls {
		srv = httptest.NewTLSServer(h)
	} else {
		srv = httptest.NewServer(h)
	}
	t.Cleanup(srv.Close)
	return srv, &hits, &withKey
}

func redirector(tls bool, to string, code int) *httptest.Server {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, to+r.URL.Path, code)
	})
	if tls {
		return httptest.NewTLSServer(h)
	}
	return httptest.NewServer(h)
}

func TestRedirectToAnotherHostNeverCarriesKey(t *testing.T) {
	for _, code := range []int{http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		other, hits, withKey := keyCatcher(t, false)
		front := redirector(false, other.URL, code)
		defer front.Close()

		_, err := New("secret", front.URL).Post(context.Background(), "/search", map[string]any{"query": "q"})
		if err == nil || !strings.Contains(err.Error(), "refused redirect") {
			t.Fatalf("%d: want refused redirect error, got %v", code, err)
		}
		if withKey.Load() != 0 || hits.Load() != 0 {
			t.Fatalf("%d: other host got %d requests, %d with the key", code, hits.Load(), withKey.Load())
		}
	}
}

func TestRedirectHTTPSToHTTPNeverCarriesKey(t *testing.T) {
	plain, hits, withKey := keyCatcher(t, false)
	front := redirector(true, plain.URL, http.StatusFound)
	defer front.Close()

	c := New("secret", front.URL)
	c.http.Transport = front.Client().Transport
	_, err := c.Do(context.Background(), Request{Method: http.MethodGet, Path: "/x"})
	if err == nil || !strings.Contains(err.Error(), "refused redirect") {
		t.Fatalf("want refused redirect error, got %v", err)
	}
	if withKey.Load() != 0 || hits.Load() != 0 {
		t.Fatalf("http target got %d requests, %d with the key", hits.Load(), withKey.Load())
	}
}

func TestCheckRedirectRules(t *testing.T) {
	req := func(u string) *http.Request {
		r, _ := http.NewRequest(http.MethodGet, u, nil)
		r.Header.Set("x-api-key", "secret")
		return r
	}
	cases := []struct {
		from, to string
		ok       bool
	}{
		{"https://api.exa.ai/a", "https://api.exa.ai/b", true},
		{"https://api.exa.ai/a", "https://API.EXA.AI/b", true},
		{"https://api.exa.ai/a", "http://api.exa.ai/b", false},
		{"https://api.exa.ai/a", "https://evil.example/b", false},
		{"https://api.exa.ai/a", "https://api.exa.ai:8443/b", false},
		{"http://127.0.0.1:1/a", "http://127.0.0.1:1/b", true},
	}
	for _, c := range cases {
		next := req(c.to)
		err := checkRedirect(next, []*http.Request{req(c.from)})
		if (err == nil) != c.ok {
			t.Errorf("%s -> %s: err = %v, want ok=%v", c.from, c.to, err, c.ok)
		}
		if !c.ok && next.Header.Get("x-api-key") != "" {
			t.Errorf("%s -> %s: key left on refused request", c.from, c.to)
		}
	}
}

func TestSameHostRedirectStillWorks(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, srv.URL+"/new", http.StatusFound)
			return
		}
		if r.Header.Get("x-api-key") != "secret" {
			t.Errorf("same-host redirect lost the key")
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	raw, err := New("secret", srv.URL).Do(context.Background(), Request{Method: http.MethodGet, Path: "/old"})
	if err != nil || string(raw) != `{"ok":true}` {
		t.Fatalf("raw=%s err=%v", raw, err)
	}
}

func TestBodyCapAndErrorTextCleaned(t *testing.T) {
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`"`))
		chunk := []byte(strings.Repeat("a", 1<<20))
		for i := 0; i < maxBody>>20+1; i++ {
			w.Write(chunk)
		}
	}))
	defer big.Close()
	if _, err := New("k", big.URL).Do(context.Background(), Request{Method: http.MethodGet, Path: "/"}); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("want size error, got %v", err)
	}

	e := ParseError(400, []byte("bad\x1b]0;title\x07 thing\u009b"))
	if e.Message != "bad]0;title thing" {
		t.Fatalf("control characters kept: %q", e.Message)
	}
}
