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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"catmemes"
	"catmemes/internal/catalog"

	"github.com/disintegration/imaging"
)

func newTestServer(t *testing.T) *Server {
	return newTestServerWith(t, []catalog.Cat{{ID: 1, File: "1.jpg", Type: "image/jpeg", Size: 1, Category: "memes"}, {ID: 2, File: "2.png", Type: "image/png", Size: 2, Category: "photos", Breed: "maine-coon"}, {ID: 3, File: "3.jpg", Type: "image/jpeg", Size: 3, Category: "photos", Coat: "calico"}})
}

func newTestServerWith(t *testing.T, cats []catalog.Cat) *Server {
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
		{"/api/cats?limit=1&page=2", 200, `"total":3,"page":2,"limit":1,"cats":[{"id":2`, "Access-Control-Allow-Origin", "*"},
		{"/api/cats?page=9", 200, `"cats":[]`, "", ""},
		{"/api/cats?category=photos&type=png", 200, `"total":1,"page":1,"limit":24,"cats":[{"id":2`, "", ""},
		{"/api/cats?coat=calico", 200, `"total":1,`, "", ""},
		{"/api/cats/4", 404, `{"error":"no cat with id 4; ids run from 1 to 3"}`, "Cache-Control", "no-store"},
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
		{"/api/breeds/Maine_Coon", 400, `{"error":"name: `, "", ""},
		{"/api/breeds/maine-coon/info", 200, `{"name":"maine-coon","description":"Gentle giant`, "", ""},
		{"/api/breeds/maine-coon/info", 200, `"count":1,"sample":{"id":2`, "", ""},
		{"/api/breeds/random", 200, `"name":"maine-coon"`, "Cache-Control", "no-store"},
		{"/api/breeds/maine-coon/random/5", 200, `{"cats":[{"id":2,`, "", ""},
		{"/api/coats", 200, `{"coats":[{"name":"calico","description":"`, "", ""},
		{"/api/coats/calico/random", 200, `"coat":"calico"`, "", ""},
		{"/api/coats/maine-coon", 404, `{"error":"no coat maine-coon; see /api/coats for the list"}`, "", ""},
		{"/api/cats/random?breed=maine-coon", 200, `{"id":2,`, "", ""},
		{"/api/cats/random?coat=calico&type=jpeg", 200, `{"id":3,`, "", ""},
		{"/api/cats/random/3?category=photos&type=png", 200, `{"cats":[{"id":2,`, "", ""},
		{"/api/cats/random?category=memes&breed=maine-coon", 404, `{"error":"no cats match those filters"}`, "", ""},
		{"/api/cats/random?type=bmp", 400, `{"error":"type: `, "", ""},
		{"/cats/random?breed=maine-coon", 302, "", "Location", "https://cdn.example.com/2.png"},
		{"/cats/300/200?category=memes", 302, "", "Location", "https://cats.example.com/images/1.jpg?fit=cover&height=200&width=300"},
		{"/cats/0/200", 400, `{"error":"width: `, "", ""},
		{"/images/1.jpg?width=10&height=10&fit=cover", 200, "", "Content-Type", "image/jpeg"},
		{"/images/1.jpg?width=10&fit=sideways", 400, `{"error":"fit: `, "", ""},
		{"/api/quiz", 404, `{"error":"not enough breeds for a quiz yet"}`, "", ""},
		{"/api/cats/daily", 200, `"id":`, "", ""},
		{"/api/stats", 200, `{"total":3,"categories":{"memes":1,"photos":2},"types":{"image/jpeg":2,"image/png":1},"breeds":1,"coats":1}`, "", ""},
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
	for _, p := range []string{"/api/cats", "/api/cats/random", "/api/cats/{id}", "/api/cats/random/{count}", "/api/categories", "/api/categories/{name}", "/api/categories/{name}/random", "/api/breeds", "/api/breeds/random", "/api/breeds/{name}", "/api/breeds/{name}/info", "/api/breeds/{name}/random", "/api/breeds/{name}/random/{count}",
		"/api/coats", "/api/coats/random", "/api/coats/{name}", "/api/coats/{name}/info", "/api/coats/{name}/random", "/api/coats/{name}/random/{count}",
		"/api/quiz", "/api/cats/daily", "/api/stats", "/cats/{width}/{height}", "/cats/random", "/cats/{id}", "/images/{file}"} {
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
	ids := map[int]bool{}
	for _, c := range out.Cats {
		ids[c.ID] = true
	}
	if len(out.Cats) != 3 || len(ids) != 3 {
		t.Errorf("got %+v, want cats 1, 2 and 3 once each", out.Cats)
	}
}

func TestEveryBreedHasADescription(t *testing.T) {
	cats, err := catalog.Parse(catmemes.CatsJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		for _, l := range []string{c.Breed, c.Coat} {
			if l != "" && descriptions[l] == "" {
				t.Errorf("%s (cat %d) has no description in breeds.go", l, c.ID)
			}
		}
	}
}

func TestQuiz(t *testing.T) {
	var cats []catalog.Cat
	for i, b := range []string{"siamese", "persian", "bengal", "sphynx", "domestic-shorthair"} {
		cats = append(cats, catalog.Cat{ID: i + 1, File: strconv.Itoa(i+1) + ".jpg", Type: "image/jpeg", Category: "photos", Breed: b})
	}
	s := newTestServerWith(t, cats)
	for range 20 {
		var q struct {
			ID      int
			Choices []string
			Answer  string
		}
		if err := json.NewDecoder(get(s, "/api/quiz").Body).Decode(&q); err != nil {
			t.Fatal(err)
		}
		if len(q.Choices) != 4 || !slices.Contains(q.Choices, q.Answer) || slices.Contains(q.Choices, "domestic-shorthair") || cats[q.ID-1].Breed != q.Answer {
			t.Fatalf("bad quiz: %+v", q)
		}
	}
}

func TestCatOfTheDayIsStableForADay(t *testing.T) {
	morning := time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC)
	if dayIndex(morning, 1000) != dayIndex(morning.Add(22*time.Hour), 1000) {
		t.Error("the same day gave two cats")
	}
	if dayIndex(morning, 1000) == dayIndex(morning.Add(24*time.Hour), 1000) && dayIndex(morning, 1000) == dayIndex(morning.Add(48*time.Hour), 1000) {
		t.Error("three days in a row gave the same cat")
	}
}
