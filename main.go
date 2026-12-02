// Command cats serves cat meme images as a small JSON + image API, plus a
// one-page frontend. It is stateless: the image list is fixed at startup.
//
// Two modes, picked by IMAGE_BASE_URL:
//   - set (production): the image list comes from the embedded cats.json and
//     image URLs point at the CDN, so no images are needed on disk.
//   - unset (local dev): images are read and served from CATS_DIR.
//
// Settings are read from the environment, and from a .env file if present.
//
// `go run . manifest` regenerates cats.json from CATS_DIR.
package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed web/index.html
var webFS embed.FS

//go:embed cats.json
var manifestJSON []byte

var contentTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
	".gif": "image/gif", ".webp": "image/webp",
}

// cat is one image. It is also the format of cats.json.
type cat struct {
	ID   int    `json:"id"`
	File string `json:"file"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

var numRe = regexp.MustCompile(`\d+`)

// loadCats lists the images in dir and gives them IDs 1..N in a stable order
// (by the number in the file name, then by name), so IDs don't change between
// deploys of the same dataset and CDN-cached URLs stay valid.
func loadCats(dir string) ([]cat, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	num := func(name string) int {
		n, _ := strconv.Atoi(numRe.FindString(name))
		return n
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int {
		if d := num(a.Name()) - num(b.Name()); d != 0 {
			return d
		}
		return strings.Compare(a.Name(), b.Name())
	})
	var cats []cat
	for _, e := range entries {
		ct, ok := contentTypes[strings.ToLower(filepath.Ext(e.Name()))]
		if !ok || !e.Type().IsRegular() {
			continue // skips _headers and anything else that isn't an image
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		cats = append(cats, cat{ID: len(cats) + 1, File: e.Name(), Type: ct, Size: info.Size()})
	}
	return cats, nil
}

// loadDotEnv sets variables from a KEY=VALUE file. Variables that are already
// set win, so real environment settings (e.g. on the host) override .env.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
			val = val[1 : len(val)-1]
		}
		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, val)
		}
	}
	return sc.Err()
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type catJSON struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

func baseURL(r *http.Request) string {
	if b := os.Getenv("BASE_URL"); b != "" {
		return strings.TrimSuffix(b, "/")
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func writeJSON(w http.ResponseWriter, cacheControl string, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", cacheControl)
	json.NewEncoder(w).Encode(v)
}

const immutable = "public, max-age=31536000, immutable"

// newHandler serves the API. If imageBase is set, images live on that CDN;
// otherwise they are read from dir.
func newHandler(cats []cat, dir, imageBase string) http.Handler {
	imageBase = strings.TrimSuffix(imageBase, "/")
	mux := http.NewServeMux()

	cdnURL := func(c cat) string { return imageBase + "/" + url.PathEscape(c.File) }
	imageURL := func(r *http.Request, c cat) string {
		if imageBase != "" {
			return cdnURL(c)
		}
		return baseURL(r) + "/cats/" + strconv.Itoa(c.ID)
	}
	toJSON := func(r *http.Request, c cat) catJSON {
		return catJSON{c.ID, c.Type, c.Size, imageURL(r, c)}
	}
	byID := func(w http.ResponseWriter, r *http.Request) (cat, bool) {
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil || id < 1 || id > len(cats) {
			http.Error(w, "cat not found", http.StatusNotFound)
			return cat{}, false
		}
		return cats[id-1], true
	}

	// GET /api/cats?page=1&limit=24 — a page of cats.
	mux.HandleFunc("GET /api/cats", func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		page = max(page, 1)
		if limit < 1 || limit > 100 {
			limit = 24
		}
		start := min((page-1)*limit, len(cats))
		end := min(start+limit, len(cats))
		out := make([]catJSON, 0, end-start)
		for _, c := range cats[start:end] {
			out = append(out, toJSON(r, c))
		}
		writeJSON(w, "public, max-age=300", map[string]any{
			"total": len(cats), "page": page, "limit": limit, "cats": out,
		})
	})

	// GET /api/cats/random — one random cat as JSON. Never cached.
	mux.HandleFunc("GET /api/cats/random", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, "no-store", toJSON(r, cats[rand.IntN(len(cats))]))
	})

	// GET /api/cats/{id} — one cat as JSON.
	mux.HandleFunc("GET /api/cats/{id}", func(w http.ResponseWriter, r *http.Request) {
		if c, ok := byID(w, r); ok {
			writeJSON(w, "public, max-age=86400", toJSON(r, c))
		}
	})

	// GET /cats/random — redirects to a random image, so <img src="/cats/random"> works.
	mux.HandleFunc("GET /cats/random", func(w http.ResponseWriter, r *http.Request) {
		c := cats[rand.IntN(len(cats))]
		target := "/cats/" + strconv.Itoa(c.ID)
		if imageBase != "" {
			target = cdnURL(c)
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, target, http.StatusFound)
	})

	// GET /cats/{id} — the image: a permanent redirect to the CDN, or the
	// bytes from disk. Either way it never changes, so it's cached forever.
	mux.HandleFunc("GET /cats/{id}", func(w http.ResponseWriter, r *http.Request) {
		c, ok := byID(w, r)
		if !ok {
			return
		}
		w.Header().Set("Cache-Control", immutable)
		if imageBase != "" {
			http.Redirect(w, r, cdnURL(c), http.StatusMovedPermanently)
			return
		}
		f, err := os.Open(filepath.Join(dir, c.File))
		if err != nil {
			http.Error(w, "cat unavailable", http.StatusInternalServerError)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			http.Error(w, "cat unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", c.Type)
		http.ServeContent(w, r, "", info.ModTime(), f)
	})

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("ok"))
	})

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.ServeFileFS(w, r, webFS, "web/index.html")
	})

	// Allow the API and images to be used from any website.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		mux.ServeHTTP(w, r)
	})
}

func main() {
	if err := loadDotEnv(".env"); err != nil {
		log.Fatalf("reading .env: %v", err)
	}
	dir := getenv("CATS_DIR", "archive/cats_from_memes")
	port := getenv("PORT", "8080")
	imageBase := os.Getenv("IMAGE_BASE_URL")

	if len(os.Args) > 1 && os.Args[1] == "manifest" {
		cats, err := loadCats(dir)
		if err != nil || len(cats) == 0 {
			log.Fatalf("no cats found in %q: %v", dir, err)
		}
		out, _ := json.MarshalIndent(cats, "", " ")
		if err := os.WriteFile("cats.json", append(out, '\n'), 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("wrote cats.json with %d cats from %s\n", len(cats), dir)
		return
	}

	var cats []cat
	var err error
	source := dir
	if imageBase != "" {
		err = json.Unmarshal(manifestJSON, &cats)
		source = "cats.json → " + imageBase
	} else {
		cats, err = loadCats(dir)
	}
	if err != nil || len(cats) == 0 {
		log.Fatalf("no cats found in %s: %v", source, err)
	}

	srv := &http.Server{Addr: ":" + port, Handler: newHandler(cats, dir, imageBase),
		ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Printf("serving %d cats from %s on :%s", len(cats), source, port)
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(shutdownCtx)
}
