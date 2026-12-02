package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testDir = "testdata/cats"

func newTestServer(t *testing.T, imageBase string) *httptest.Server {
	t.Helper()
	cats, err := loadCats(testDir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newHandler(cats, testDir, imageBase))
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
	cats, err := loadCats(testDir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range cats {
		got = append(got, c.File)
	}
	if want := "1.jpg,2.png,3.png,10.png"; strings.Join(got, ",") != want { // numeric order, notes.txt skipped
		t.Fatalf("got %v, want %s", got, want)
	}
}

func TestEmbeddedManifest(t *testing.T) {
	var cats []cat
	if err := json.Unmarshal(manifestJSON, &cats); err != nil || len(cats) == 0 {
		t.Fatalf("cats.json is empty or invalid: %v", err)
	}
	for i, c := range cats {
		if c.ID != i+1 || c.File == "" || !strings.HasPrefix(c.Type, "image/") {
			t.Fatalf("bad manifest entry %d: %+v", i, c)
		}
	}
}

func TestLoadDotEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(path, []byte("# comment\nDOTENV_A=from-file\nexport DOTENV_B=\"quoted\"\nDOTENV_C=from-file\n"), 0o644)
	t.Setenv("DOTENV_C", "from-env")
	if err := loadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Unsetenv("DOTENV_A"); os.Unsetenv("DOTENV_B") })
	if a, b, c := os.Getenv("DOTENV_A"), os.Getenv("DOTENV_B"), os.Getenv("DOTENV_C"); a != "from-file" || b != "quoted" || c != "from-env" {
		t.Fatalf("got A=%q B=%q C=%q", a, b, c)
	}
	if err := loadDotEnv(filepath.Join(t.TempDir(), "missing")); err != nil {
		t.Fatalf("missing .env should be fine: %v", err)
	}
}

func TestList(t *testing.T) {
	srv := newTestServer(t, "")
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

func TestImageFromDisk(t *testing.T) {
	srv := newTestServer(t, "")
	res := get(t, srv.URL+"/cats/2")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" ||
		res.Header.Get("Cache-Control") != immutable {
		t.Fatalf("bad image response: %d %v", res.StatusCode, res.Header)
	}
	for _, path := range []string{"/cats/0", "/cats/5", "/cats/abc", "/api/cats/99"} {
		if code := get(t, srv.URL+path).StatusCode; code != 404 {
			t.Errorf("%s: got %d, want 404", path, code)
		}
	}
}

func TestImageFromCDN(t *testing.T) {
	srv := newTestServer(t, "https://cdn.example/")
	res := get(t, srv.URL+"/cats/4")
	if res.StatusCode != 301 || res.Header.Get("Location") != "https://cdn.example/10.png" ||
		res.Header.Get("Cache-Control") != immutable {
		t.Fatalf("bad CDN redirect: %d %v", res.StatusCode, res.Header)
	}
	var cat struct{ URL string }
	json.NewDecoder(get(t, srv.URL+"/api/cats/1").Body).Decode(&cat)
	if cat.URL != "https://cdn.example/1.jpg" {
		t.Fatalf("JSON url should point at the CDN, got %q", cat.URL)
	}
	if loc := get(t, srv.URL+"/cats/random").Header.Get("Location"); !strings.HasPrefix(loc, "https://cdn.example/") {
		t.Fatalf("random should redirect straight to the CDN, got %q", loc)
	}
}

func TestRandom(t *testing.T) {
	srv := newTestServer(t, "")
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
	srv := newTestServer(t, "")
	res := get(t, srv.URL+"/")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("bad index: %d %v", res.StatusCode, res.Header)
	}
}
