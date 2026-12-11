package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoutes(t *testing.T) {
	h := Handler("")
	cases := []struct {
		path, host, origin string
		want               int
	}{
		{"/api/health", "127.0.0.1:7420", "", 200},
		{"/api/blame", "localhost:7420", "", 501},
		{"/api/health", "evil.example:7420", "", 403},
		{"/api/health", "127.0.0.1:7420", "http://evil.example", 403},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, c.path, nil)
		req.Host = c.host
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s host=%s origin=%s: %d, want %d", c.path, c.host, c.origin, rec.Code, c.want)
		}
	}
}
