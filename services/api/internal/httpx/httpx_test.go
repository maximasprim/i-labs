package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func req(remote, xff string) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = remote
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	return r
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name, remote, xff string
		hops              int
		want              string
	}{
		{"no trust: header ignored", "10.0.0.5:4000", "1.2.3.4", 0, "10.0.0.5"},
		{"one proxy appends the real client", "10.0.0.5:4000", "203.0.113.7", 1, "203.0.113.7"},
		{"visitor-supplied entries on the left are ignored", "10.0.0.5:4000", "6.6.6.6, 203.0.113.7", 1, "203.0.113.7"},
		{"two trusted proxies", "10.0.0.5:4000", "6.6.6.6, 203.0.113.7, 198.51.100.2", 2, "203.0.113.7"},
		{"fewer entries than hops falls back to the first", "10.0.0.5:4000", "203.0.113.7", 3, "203.0.113.7"},
		{"garbage in the header falls back to the socket", "10.0.0.5:4000", "not-an-ip", 1, "10.0.0.5"},
		{"header missing falls back to the socket", "10.0.0.5:4000", "", 1, "10.0.0.5"},
		{"ipv6", "[::1]:4000", "2001:db8::1", 1, "2001:db8::1"},
	}
	for _, c := range cases {
		if got := ClientIP(req(c.remote, c.xff), c.hops); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestRateLimiterSeparatesVisitorsBehindAProxy(t *testing.T) {
	rl := NewRateLimiter(2, time.Minute)
	rl.TrustedHops = 1
	h := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	hit := func(xff string) int {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req("10.0.0.5:4000", xff)) // every request arrives from the same Next.js server
		return rr.Code
	}
	if hit("1.1.1.1") != 200 || hit("1.1.1.1") != 200 || hit("1.1.1.1") != 429 {
		t.Fatal("one visitor should be limited after 2 requests")
	}
	if hit("2.2.2.2") != 200 {
		t.Fatal("a different visitor must not share the first visitor's limit")
	}
	if hit("9.9.9.9, 1.1.1.1") != 429 {
		t.Fatal("prepending a fake address must not reset the limit")
	}
}

func TestRateLimiterWithoutTrustUsesTheSocket(t *testing.T) {
	rl := NewRateLimiter(1, time.Minute)
	h := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	do := func(xff string) int {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req("10.0.0.5:4000", xff))
		return rr.Code
	}
	if do("1.1.1.1") != 200 || do("8.8.8.8") != 429 {
		t.Fatal("untrusted X-Forwarded-For must not let a visitor pick a fresh identity")
	}
}
