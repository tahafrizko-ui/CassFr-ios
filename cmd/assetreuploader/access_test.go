package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func TestLoopbackOnly(t *testing.T) {
	for _, h := range []string{"", "localhost", "127.0.0.1", "::1", "[::1]", "127.0.0.5"} {
		if !loopbackOnly(h) {
			t.Errorf("%q should be loopback", h)
		}
	}
	for _, h := range []string{"0.0.0.0", "192.168.1.20", "::", "myhost.lan"} {
		if loopbackOnly(h) {
			t.Errorf("%q should not be loopback", h)
		}
	}
}

func TestCheckBindSettings(t *testing.T) {
	if err := checkBindSettings("127.0.0.1", ""); err != nil {
		t.Errorf("loopback without token should be fine: %v", err)
	}
	if err := checkBindSettings("0.0.0.0", ""); err == nil {
		t.Error("network host without token must be refused")
	}
	if err := checkBindSettings("0.0.0.0", "   "); err == nil {
		t.Error("blank token must count as no token")
	}
	if err := checkBindSettings("0.0.0.0", "s3cret"); err != nil {
		t.Errorf("network host with token should be fine: %v", err)
	}
}

func TestNoTokenMeansNoChangeAndNoCORS(t *testing.T) {
	h := withAccessControl("", okHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 {
		t.Fatalf("got %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("CORS headers must not be sent when no token is configured")
	}
}

func TestTokenRequired(t *testing.T) {
	h := withAccessControl("s3cret", okHandler())

	cases := []struct {
		name   string
		build  func() *http.Request
		want   int
		cookie bool
	}{
		{"no token", func() *http.Request { return httptest.NewRequest("GET", "/", nil) }, 401, false},
		{"wrong header", func() *http.Request {
			r := httptest.NewRequest("GET", "/", nil)
			r.Header.Set(tokenHeader, "nope")
			return r
		}, 401, false},
		{"right header", func() *http.Request {
			r := httptest.NewRequest("GET", "/", nil)
			r.Header.Set(tokenHeader, "s3cret")
			return r
		}, 200, false},
		{"right query sets cookie", func() *http.Request { return httptest.NewRequest("GET", "/ui?token=s3cret", nil) }, 200, true},
		{"wrong query", func() *http.Request { return httptest.NewRequest("GET", "/ui?token=bad", nil) }, 401, false},
		{"right cookie", func() *http.Request {
			r := httptest.NewRequest("GET", "/status", nil)
			r.AddCookie(&http.Cookie{Name: tokenCookie, Value: "s3cret"})
			return r
		}, 200, false},
		{"post needs token", func() *http.Request { return httptest.NewRequest("POST", "/reupload", nil) }, 401, false},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, c.build())
		if rec.Code != c.want {
			t.Errorf("%s: got %d want %d", c.name, rec.Code, c.want)
		}
		if c.cookie && len(rec.Result().Cookies()) == 0 {
			t.Errorf("%s: expected a cookie to be set", c.name)
		}
	}
}

func TestPreflightAllowedWithoutToken(t *testing.T) {
	h := withAccessControl("s3cret", okHandler())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("OPTIONS", "/reupload", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight got %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Headers") == "" {
		t.Fatal("preflight must list allowed headers")
	}
}

func TestListenAddrs(t *testing.T) {
	req, opt := listenAddrs("127.0.0.1", "38073")
	if req != "127.0.0.1:38073" || len(opt) != 1 || opt[0] != "[::1]:38073" {
		t.Errorf("loopback addrs wrong: %q %v", req, opt)
	}
	req, opt = listenAddrs("0.0.0.0", "38073")
	if req != "0.0.0.0:38073" || len(opt) != 0 {
		t.Errorf("network addrs wrong: %q %v", req, opt)
	}
}
