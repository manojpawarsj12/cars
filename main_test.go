package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T) *server {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "1.jpg"), []byte("\xff\xd8\xffjpeg"), 0o644)
	os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("nope"), 0o644)
	os.WriteFile(filepath.Join(dir, "404.html"), []byte("<h1>404</h1>"), 0o644)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>home</h1>"), 0o644)
	s, err := newServer([]byte(`[{"id":1,"file":"1.jpg","type":"image/jpeg","size":7},{"id":2,"file":"2.png","type":"image/png","size":9}]`),
		"https://cats.test", "", dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func get(s *server, method, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

func TestRoutes(t *testing.T) {
	s := testServer(t)
	cases := []struct {
		method, path string
		status       int
		body, header string
	}{
		{"GET", "/healthz", 200, "ok", ""},
		{"GET", "/", 200, "home", ""},
		{"GET", "/nope", 404, "404", ""},
		{"POST", "/api/cats", 405, "only GET", ""},
		{"GET", "/api/cats?page=1&limit=1", 200, `"url":"https://cats.test/images/1.jpg"`, ""},
		{"GET", "/api/cats?page=5", 200, `"cats":[]`, ""},
		{"GET", "/api/cats?limit=101", 400, "limit must be", ""},
		{"GET", "/api/cats?limit=1x", 400, "limit must be", ""},
		{"GET", "/api/cats/2", 200, `"id":2`, ""},
		{"GET", "/api/cats/3", 404, "ids run from 1 to 2", ""},
		{"GET", "/api/cats/abc", 400, "positive whole number", ""},
		{"GET", "/api/cats/random", 200, `"url":"https://cats.test/images/`, ""},
		{"GET", "/cats/1", 301, "", "https://cats.test/images/1.jpg"},
		{"GET", "/cats/random", 302, "", "https://cats.test/images/"},
		{"GET", "/api/other", 404, "unknown endpoint", ""},
		{"GET", "/images/1.jpg", 200, "jpeg", ""},
		{"GET", "/images/secret.txt", 404, "no such image", ""},
		{"GET", "/images/2.png", 404, "no such image", ""}, // listed but missing on disk
		{"GET", "/images/../main.go", 404, "", ""},
	}
	for _, c := range cases {
		w := get(s, c.method, c.path)
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.body) || !strings.HasPrefix(w.Header().Get("Location"), c.header) {
			t.Errorf("%s %s: got %d %q location %q", c.method, c.path, w.Code, w.Body.String(), w.Header().Get("Location"))
		}
	}
}

func TestImageBaseURL(t *testing.T) {
	s := testServer(t)
	s.imageBase = "https://cdn.test"
	if w := get(s, "GET", "/cats/1"); w.Header().Get("Location") != "https://cdn.test/1.jpg" {
		t.Errorf("got %q", w.Header().Get("Location"))
	}
}

func TestRateLimit(t *testing.T) {
	l := newLimiter(2, time.Minute)
	now := time.Now()
	if !l.allow("a", now) || !l.allow("a", now) || l.allow("a", now) || !l.allow("b", now) {
		t.Error("limit not applied per key")
	}
	if !l.allow("a", now.Add(time.Minute)) {
		t.Error("window did not reset")
	}
}

func TestClientKey(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "[2001:db8:1:2:3:4:5:6]:1234"
	if k := clientKey(r, ""); k != "2001:db8:1:2::/64" {
		t.Errorf("ipv6 got %q", k)
	}
	r.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	if k := clientKey(r, "X-Forwarded-For"); k != "203.0.113.9" {
		t.Errorf("header got %q", k)
	}
}
