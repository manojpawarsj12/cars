package server

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"catmemes/internal/catalog"
)

func testServer(t *testing.T) *Server {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "1.jpg"), []byte("\xff\xd8\xffjpeg"), 0o644)
	os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("nope"), 0o644)
	os.WriteFile(filepath.Join(dir, "404.html"), []byte("<h1>404</h1>"), 0o644)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>home</h1>"), 0o644)
	cats := []catalog.Cat{{ID: 1, File: "1.jpg", Type: "image/jpeg", Size: 7}, {ID: 2, File: "2.png", Type: "image/png", Size: 9}}
	return New(cats, "https://cats.test", "", dir, dir)
}

func get(s *Server, method, target string) *httptest.ResponseRecorder {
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
