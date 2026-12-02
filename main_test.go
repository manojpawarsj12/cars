package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	cats, err := loadCats("testdata/cats")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newHandler(cats))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, url string) *http.Response {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestLoadCatsOrderAndFilter(t *testing.T) {
	cats, err := loadCats("testdata/cats")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range cats {
		got = append(got, c.path[len("testdata/cats/"):])
	}
	want := "cat (1).jpg,cat (1).png,cat (2).png,cat (10).png" // numeric order, notes.txt skipped
	if strings.Join(got, ",") != want {
		t.Fatalf("got %v, want %s", got, want)
	}
}

func TestList(t *testing.T) {
	srv := newTestServer(t)
	res := get(t, srv.URL+"/api/cats?page=2&limit=3")
	var body struct {
		Total int
		Cats  []struct {
			ID  int
			URL string
		}
	}
	json.NewDecoder(res.Body).Decode(&body)
	if body.Total != 4 || len(body.Cats) != 1 || body.Cats[0].ID != 4 || body.Cats[0].URL != srv.URL+"/cats/4" {
		t.Fatalf("unexpected page: %+v", body)
	}
	if res.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Error("missing CORS header")
	}
}

func TestImage(t *testing.T) {
	srv := newTestServer(t)
	res := get(t, srv.URL+"/cats/2")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" ||
		!strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("bad image response: %d %v", res.StatusCode, res.Header)
	}
	for _, path := range []string{"/cats/0", "/cats/5", "/cats/abc", "/api/cats/99"} {
		if code := get(t, srv.URL+path).StatusCode; code != 404 {
			t.Errorf("%s: got %d, want 404", path, code)
		}
	}
}

func TestRandom(t *testing.T) {
	srv := newTestServer(t)
	res := get(t, srv.URL+"/cats/random")
	if res.StatusCode != 302 || !strings.HasPrefix(res.Header.Get("Location"), "/cats/") ||
		res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("bad redirect: %d %v", res.StatusCode, res.Header)
	}
	var cat struct{ ID int }
	json.NewDecoder(get(t, srv.URL+"/api/cats/random").Body).Decode(&cat)
	if cat.ID < 1 || cat.ID > 4 {
		t.Fatalf("random id out of range: %d", cat.ID)
	}
}

func TestFrontend(t *testing.T) {
	srv := newTestServer(t)
	res := get(t, srv.URL+"/")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("bad index: %d %v", res.StatusCode, res.Header)
	}
}
