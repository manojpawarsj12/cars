package server

import (
	"encoding/json"
	"image"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"catmemes"
	"catmemes/internal/catalog"

	"github.com/disintegration/imaging"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	web, images := t.TempDir(), t.TempDir()
	for name, body := range map[string]string{
		"index.html":  `<link rel="canonical" href="{{.SiteURL}}/">`,
		"robots.txt":  "Sitemap: {{.SiteURL}}/sitemap.xml",
		"sitemap.xml": `<?xml version="1.0"?><loc>{{.SiteURL}}/</loc>`,
		"site.css":    "body{}",
	} {
		if err := os.WriteFile(filepath.Join(web, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := imaging.Save(imaging.New(400, 200, image.Black.C), filepath.Join(images, "1.jpg")); err != nil {
		t.Fatal(err)
	}
	cats := []catalog.Cat{{ID: 1, File: "1.jpg", Type: "image/jpeg", Size: 1, Category: "memes"}, {ID: 2, File: "2.png", Type: "image/png", Size: 2, Category: "photos", Breed: "maine-coon"}}
	s, err := New(cats, "https://cats.example.com", "https://cdn.example.com", web, images, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func get(s *Server, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

func TestAPI(t *testing.T) {
	s := newTestServer(t)
	cases := []struct {
		target                                string
		wantStatus                            int
		wantBody, wantHeader, wantHeaderValue string
	}{
		{"/api/cats/1", 200, `"url":"https://cdn.example.com/1.jpg"`, "Cache-Control", immutable},
		{"/api/cats/random", 200, `"id":`, "Cache-Control", "no-store"},
		{"/api/cats?limit=1&page=2", 200, `"total":2,"page":2,"limit":1,"cats":[{"id":2`, "Access-Control-Allow-Origin", "*"},
		{"/api/cats?page=9", 200, `"cats":[]`, "", ""},
		{"/api/cats/3", 404, `{"error":"no cat with id 3; ids run from 1 to 2"}`, "Cache-Control", "no-store"},
		{"/api/cats/abc", 400, `{"error":"id: `, "", ""},
		{"/api/cats?limit=101", 400, `{"error":"limit: `, "", ""},
		{"/api/cats/1", 200, `"category":"memes"`, "", ""},
		{"/api/cats/random/2", 200, `"cats":[{"id":`, "Cache-Control", "no-store"},
		{"/api/cats/random/51", 400, `{"error":"count: `, "", ""},
		{"/api/categories", 200, `{"categories":[{"name":"memes","description":`, "", ""},
		{"/api/categories/memes?limit=1", 200, `"total":1,"page":1,"limit":1,"cats":[{"id":1`, "", ""},
		{"/api/categories/memes/random", 200, `"category":"memes"`, "Cache-Control", "no-store"},
		{"/api/categories/submitted", 404, `{"error":"no cats in category submitted yet"}`, "", ""},
		{"/api/breeds", 200, `{"breeds":[{"name":"maine-coon","description":"`, "", ""},
		{"/api/breeds/maine-coon", 200, `"total":1,"page":1,"limit":24,"cats":[{"id":2,"category":"photos","breed":"maine-coon"`, "", ""},
		{"/api/breeds/maine-coon/random", 200, `"breed":"maine-coon"`, "Cache-Control", "no-store"},
		{"/api/breeds/dachshund", 404, `{"error":"no breed dachshund; see /api/breeds for the list"}`, "", ""},
		{"/api/breeds/Maine_Coon", 400, `{"error":"breed: `, "", ""},
		{"/api/categories/dogs", 400, `{"error":"name: `, "", ""},
		{"/api/nope", 404, `{"error":"unknown endpoint`, "", ""},
		{"/cats/1", 301, "", "Location", "https://cdn.example.com/1.jpg"},
		{"/cats/1?width=300", 301, "", "Location", "https://cats.example.com/images/1.jpg?width=300"},
		{"/cats/random?height=5000", 400, `{"error":"height: `, "", ""},
		{"/cats/random", 302, "", "Cache-Control", "no-store"},
		{"/images/1.jpg?width=100", 200, "", "Content-Type", "image/jpeg"},
		{"/images/2.png", 404, `{"error":"no such image"}`, "", ""},
		{"/images/x.jpg", 404, `{"error":"no such image"}`, "", ""},
		{"/openapi.json", 200, `"operationId":"listCats"`, "", ""},
		{"/docs", 200, "swagger-ui", "", ""},
		{"/", 200, `href="https://cats.example.com/"`, "Cache-Control", "no-cache"},
		{"/robots.txt", 200, "Sitemap: https://cats.example.com/sitemap.xml", "", ""},
		{"/sitemap.xml", 200, "<loc>https://cats.example.com/</loc>", "", ""},
		{"/site.css", 200, "body{}", "", ""},
		{"/nope", 404, "Page not found", "", ""},
	}
	for _, c := range cases {
		w := get(s, c.target)
		body, _ := io.ReadAll(w.Body)
		if w.Code != c.wantStatus {
			t.Errorf("%s: status %d, want %d; body %s", c.target, w.Code, c.wantStatus, body)
		}
		if !strings.Contains(string(body), c.wantBody) {
			t.Errorf("%s: body %s, want it to contain %s", c.target, body, c.wantBody)
		}
		if c.wantHeader != "" && w.Header().Get(c.wantHeader) != c.wantHeaderValue {
			t.Errorf("%s: %s is %q, want %q", c.target, c.wantHeader, w.Header().Get(c.wantHeader), c.wantHeaderValue)
		}
	}
}

func TestResizedImageSize(t *testing.T) {
	w := get(newTestServer(t), "/images/1.jpg?width=100")
	img, _, err := image.Decode(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 100 || b.Dy() != 50 {
		t.Errorf("resized to %dx%d, want 100x50", b.Dx(), b.Dy())
	}
}

func TestSpecDocumentsEveryEndpoint(t *testing.T) {
	var spec struct{ Paths map[string]any }
	if err := json.NewDecoder(get(newTestServer(t), "/openapi.json").Body).Decode(&spec); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/api/cats", "/api/cats/random", "/api/cats/{id}", "/api/cats/random/{count}", "/api/categories", "/api/categories/{name}", "/api/categories/{name}/random", "/api/breeds", "/api/breeds/{breed}", "/api/breeds/{breed}/random", "/cats/random", "/cats/{id}", "/images/{file}"} {
		if _, ok := spec.Paths[p]; !ok {
			t.Errorf("spec is missing %s", p)
		}
	}
}

func TestRandomCatsAreDifferent(t *testing.T) {
	var out struct{ Cats []catOut }
	// More than there are cats: all of them, each once.
	if err := json.NewDecoder(get(newTestServer(t), "/api/cats/random/50").Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out.Cats) != 2 || out.Cats[0].ID == out.Cats[1].ID {
		t.Errorf("got %+v, want cats 1 and 2 once each", out.Cats)
	}
}

func TestEveryBreedHasADescription(t *testing.T) {
	cats, err := catalog.Parse(catmemes.CatsJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		if c.Breed != "" && breedInfo[c.Breed] == "" {
			t.Errorf("breed %s (cat %d) has no description in breeds.go", c.Breed, c.ID)
		}
	}
}
