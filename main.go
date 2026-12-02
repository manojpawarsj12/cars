// Command cats serves a folder of cat meme images as a small JSON + image API,
// plus a one-page frontend. It is stateless: the image list is built once at
// startup from CATS_DIR and never changes while the process runs.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"log"
	"math/rand/v2"
	"net/http"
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

var contentTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
	".gif": "image/gif", ".webp": "image/webp",
}

type cat struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	path string
	mod  time.Time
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
			continue // skips Zone.Identifier files and anything that isn't an image
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		cats = append(cats, cat{ID: len(cats) + 1, Type: ct, Size: info.Size(),
			path: filepath.Join(dir, e.Name()), mod: info.ModTime()})
	}
	return cats, nil
}

type catJSON struct {
	cat
	URL string `json:"url"`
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

func newHandler(cats []cat) http.Handler {
	mux := http.NewServeMux()
	toJSON := func(r *http.Request, c cat) catJSON {
		return catJSON{c, baseURL(r) + "/cats/" + strconv.Itoa(c.ID)}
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
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "/cats/"+strconv.Itoa(rand.IntN(len(cats))+1), http.StatusFound)
	})

	// GET /cats/{id} — the image bytes. Immutable, so a CDN can cache it forever.
	mux.HandleFunc("GET /cats/{id}", func(w http.ResponseWriter, r *http.Request) {
		c, ok := byID(w, r)
		if !ok {
			return
		}
		f, err := os.Open(c.path)
		if err != nil {
			http.Error(w, "cat unavailable", http.StatusInternalServerError)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", c.Type)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeContent(w, r, "", c.mod, f)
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
	dir := os.Getenv("CATS_DIR")
	if dir == "" {
		dir = "archive/cats_from_memes"
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	cats, err := loadCats(dir)
	if err != nil || len(cats) == 0 {
		log.Fatalf("no cats found in %q: %v", dir, err)
	}

	srv := &http.Server{Addr: ":" + port, Handler: newHandler(cats),
		ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Printf("serving %d cats from %s on :%s", len(cats), dir, port)
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(shutdownCtx)
}
