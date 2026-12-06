// Package server is the HTTP handler: the JSON API, the image origin and the page's static files.
// Images are served from imagesDir at /images/{file}; a CDN in front caches them, and every miss
// is read from those local files. API image URLs point at imageBase, or at siteURL/images if empty.
package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"catmemes/internal/catalog"
	"catmemes/internal/resize"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-playground/validator/v10"
	"github.com/unrolled/secure"
)

type catOut struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

const immutable = "public, max-age=31536000, immutable"

var wholeNum = regexp.MustCompile(`^\d{1,9}$`)

// Server serves the site; create it with New.
type Server struct {
	cats      []catalog.Cat
	byFile    map[string]catalog.Cat
	imageBase string // no trailing slash
	csp       string // Content-Security-Policy for every response
	static    http.Dir
	images    string
	log       *slog.Logger // gets one line per 4xx/5xx response
	resizer   *resize.Pool
	router    chi.Router
}

// New returns the handler for cats; siteURL is the site's public address, without a trailing slash.
// Every 4xx and 5xx response is logged to logger.
func New(cats []catalog.Cat, siteURL, imageBase, staticDir, imagesDir string, logger *slog.Logger) *Server {
	if imageBase == "" {
		imageBase = siteURL + "/images"
	}
	s := &Server{
		cats:      cats,
		byFile:    make(map[string]catalog.Cat, len(cats)),
		imageBase: strings.TrimSuffix(imageBase, "/"),
		static:    http.Dir(staticDir),
		images:    imagesDir,
		log:       logger,
		resizer:   resize.NewPool(runtime.NumCPU()),
		// Only this site's own scripts and styles run; images may come from any https host (the CDN),
		// and the code examples' Run button may call SITE_URL.
		csp: "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' https: data:; connect-src 'self' " + siteURL +
			"; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; upgrade-insecure-requests",
	}
	for _, c := range cats {
		s.byFile[c.File] = c
	}
	s.router = s.routes()
	return s
}

func (s *Server) imageURL(c catalog.Cat) string { return s.imageBase + "/" + url.PathEscape(c.File) }

func (s *Server) toJSON(c catalog.Cat) catOut {
	return catOut{ID: c.ID, Type: c.Type, Size: c.Size, URL: s.imageURL(c)}
}

// Public, read-only API: any site may call it.
func cors(h http.Header) {
	h.Set("Access-Control-Allow-Origin", "*")
}

func writeJSON(w http.ResponseWriter, status int, cacheControl string, data any) {
	cors(w.Header())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", cacheControl)
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// Every API error is JSON: { "error": "<what went wrong>" }, never cached.
func apiError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, "no-store", map[string]string{"error": msg})
}

func redirect(w http.ResponseWriter, location string, status int, cacheControl string) {
	cors(w.Header())
	w.Header().Set("Location", location)
	w.Header().Set("Cache-Control", cacheControl)
	w.WriteHeader(status)
}

// An HTML error page from the built site (404.html or 500.html), with the right status.
func (s *Server) errorPage(w http.ResponseWriter, status int) {
	w.Header().Set("Cache-Control", "no-store")
	page, err := os.ReadFile(filepath.Join(string(s.static), strconv.Itoa(status)+".html"))
	if err != nil { // plain text if the page itself can't be loaded
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(status)
		if status == 404 {
			w.Write([]byte("Page not found"))
		} else {
			w.Write([]byte("Something went wrong"))
		}
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(page)
}

func isAPI(p string) bool { return strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/cats/") }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.router.ServeHTTP(w, r) }

func (s *Server) routes() chi.Router {
	r := chi.NewRouter()
	// Security headers on every response. nosniff stops browsers guessing other content types.
	headers := secure.New(secure.Options{
		ContentSecurityPolicy:   s.csp,
		ContentTypeNosniff:      true,
		FrameDeny:               true,
		ReferrerPolicy:          "strict-origin-when-cross-origin",
		PermissionsPolicy:       "camera=(), microphone=(), geolocation=(), payment=(), usb=()",
		CrossOriginOpenerPolicy: "same-origin",
		STSSeconds:              31536000,
		STSIncludeSubdomains:    true,
		ForceSTSHeader:          true, // HTTPS ends at the proxy in front, so this server only sees plain HTTP
	})
	r.Use(s.logRequests, headers.Handler, onlyGetHead, middleware.GetHead) // GetHead answers HEAD with the GET handler
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("ok"))
	})
	r.Get("/images/{file}", s.serveImage)
	r.Get("/api/cats", s.listCats)
	r.Get("/api/cats/random", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, "no-store", s.toJSON(s.cats[rand.IntN(len(s.cats))]))
	})
	r.Get("/api/cats/{id}", func(w http.ResponseWriter, r *http.Request) {
		if c, ok := s.findCat(w, chi.URLParam(r, "id")); ok {
			writeJSON(w, 200, immutable, s.toJSON(c)) // A cat's ID and data never change.
		}
	})
	r.Get("/cats/random", func(w http.ResponseWriter, r *http.Request) {
		if size, ok := parseSize(w, r.URL.Query()); ok {
			redirect(w, s.imageURL(s.cats[rand.IntN(len(s.cats))])+size.query(), 302, "no-store")
		}
	})
	r.Get("/cats/{id}", func(w http.ResponseWriter, r *http.Request) {
		if c, ok := s.findCat(w, chi.URLParam(r, "id")); ok {
			if size, ok := parseSize(w, r.URL.Query()); ok {
				redirect(w, s.imageURL(c)+size.query(), 301, immutable) // An image never changes, so its redirect is cached forever.
			}
		}
	})
	// Anything else: an unknown API endpoint, or a file of the page.
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if isAPI(r.URL.Path) {
			apiError(w, 404, "unknown endpoint; see the endpoint list at /")
		} else if !s.serveStatic(w, r) {
			s.errorPage(w, 404)
		}
	})
	return r
}

// onlyGetHead answers every other method with 405, on every path.
func onlyGetHead(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			apiError(w, 405, "only GET and HEAD are supported")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// logRequests turns a panic into a 500 response, and logs every 4xx and 5xx response
// and every request that asks for a resized image (?width= or ?height=).
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		start := time.Now()
		w := middleware.NewWrapResponseWriter(rw, r.ProtoMajor)
		var panicked any
		defer func() {
			if panicked = recover(); panicked != nil {
				if isAPI(r.URL.Path) { // the details go to the log, never to the client
					apiError(w, 500, "internal server error")
				} else {
					s.errorPage(w, 500)
				}
			}
			q := r.URL.Query()
			resized := q.Has("width") || q.Has("height")
			if w.Status() < 400 && !resized {
				return
			}
			attrs := []any{
				"status", w.Status(),
				"method", r.Method,
				"path", r.URL.Path,
				"query", r.URL.RawQuery,
				"remote", r.RemoteAddr,
				"forwarded_for", r.Header.Get("X-Forwarded-For"),
				"user_agent", r.UserAgent(),
				"duration_ms", time.Since(start).Milliseconds(),
			}
			if panicked != nil {
				attrs = append(attrs, "panic", fmt.Sprint(panicked), "stack", string(debug.Stack()))
			}
			switch {
			case w.Status() >= 500:
				s.log.Error("server error", attrs...)
			case w.Status() >= 400:
				s.log.Warn("client error", attrs...)
			default:
				s.log.Info("resize request", append(attrs, "width", q.Get("width"), "height", q.Get("height"))...)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// A page of cats: /api/cats?page=1&limit=24 (limit 1..100).
func (s *Server) listCats(w http.ResponseWriter, r *http.Request) {
	page, ok := wholeNumber(w, r, "page", 1, 1, 1e9)
	if !ok {
		return
	}
	limit, ok := wholeNumber(w, r, "limit", 24, 1, 100)
	if !ok {
		return
	}
	out := []catOut{}
	for i := (page - 1) * limit; i < len(s.cats) && i < page*limit; i++ {
		out = append(out, s.toJSON(s.cats[i]))
	}
	// Pages only change when memes are added, so a cached copy is fine for an hour,
	// and can be shown instantly for a week while a fresh one loads in the background.
	writeJSON(w, 200, "public, max-age=3600, stale-while-revalidate=604800",
		map[string]any{"total": len(s.cats), "page": page, "limit": limit, "cats": out})
}

// Parses a cat id, writing a 400/404 error when it is bad.
func (s *Server) findCat(w http.ResponseWriter, raw string) (catalog.Cat, bool) {
	if !wholeNum.MatchString(raw) {
		apiError(w, 400, "id must be a positive whole number, e.g. /cats/42")
		return catalog.Cat{}, false
	}
	id, _ := strconv.Atoi(raw)
	if id < 1 || id > len(s.cats) {
		apiError(w, 404, fmt.Sprintf("no cat with id %d; ids run from 1 to %d", id, len(s.cats)))
		return catalog.Cat{}, false
	}
	return s.cats[id-1], true
}

// Parses an optional whole-number query parameter, writing a 400 error when it is bad.
func wholeNumber(w http.ResponseWriter, r *http.Request, name string, fallback, min, max int) (int, bool) {
	q := r.URL.Query()
	if !q.Has(name) {
		return fallback, true
	}
	n, err := strconv.Atoi(q.Get(name))
	if !wholeNum.MatchString(q.Get(name)) || err != nil || n < min || n > max {
		apiError(w, 400, fmt.Sprintf("%s must be a whole number from %d to %d", name, min, max))
		return 0, false
	}
	return n, true
}

// The CDN's origin for images. Only files listed in cats.json are served, so nothing else
// in IMAGES_DIR leaks. Images never change, so the CDN and browsers may keep them forever.
func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	c, ok := s.byFile[chi.URLParam(r, "file")]
	if !ok {
		apiError(w, 404, "no such image")
		return
	}
	size, ok := parseSize(w, r.URL.Query())
	if !ok {
		return
	}
	path := filepath.Join(s.images, c.File)
	f, err := os.Open(path)
	if err != nil {
		s.log.Error("image listed in cats.json but unreadable", "file", c.File, "err", err)
		apiError(w, 404, "no such image")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		apiError(w, 500, "internal server error")
		return
	}
	cors(w.Header())
	w.Header().Set("Cache-Control", immutable) // the URL includes the size, so a resized copy never changes either
	if !size.set() {
		w.Header().Set("Content-Type", c.Type)
		http.ServeContent(w, r, c.File, st.ModTime(), f)
		return
	}
	// shortcut: resized copies aren't stored, so each size is recomputed until the CDN caches it; add a disk cache if CPU becomes a problem.
	data, contentType, err := s.resizer.Resize(r.Context(), path, size.width(), size.height())
	if err != nil {
		if r.Context().Err() != nil {
			return // the client went away
		}
		s.log.Error("resize failed", "file", c.File, "err", err)
		apiError(w, 500, "internal server error")
		return
	}
	w.Header().Set("Content-Type", contentType)
	http.ServeContent(w, r, c.File, st.ModTime(), bytes.NewReader(data))
}

const maxSide = 4000

var validate = validator.New(validator.WithRequiredStructEnabled())

// sizeParams are the optional ?width= and ?height= of an image request, in pixels.
// Give one to keep the aspect ratio, or both for exactly that size.
type sizeParams struct {
	Width  *int `validate:"omitempty,min=1,max=4000"`
	Height *int `validate:"omitempty,min=1,max=4000"`
}

// parseSize reads ?width= and ?height=, writing a 400 error when either is bad.
func parseSize(w http.ResponseWriter, q url.Values) (sizeParams, bool) {
	var p sizeParams
	for _, f := range []struct {
		name string
		dst  **int
	}{{"width", &p.Width}, {"height", &p.Height}} {
		if !q.Has(f.name) {
			continue
		}
		n, err := strconv.Atoi(q.Get(f.name))
		if err != nil {
			apiError(w, 400, fmt.Sprintf("%s must be a whole number from 1 to %d", f.name, maxSide))
			return p, false
		}
		*f.dst = &n
	}
	var errs validator.ValidationErrors
	if err := validate.Struct(p); errors.As(err, &errs) {
		apiError(w, 400, fmt.Sprintf("%s must be a whole number from 1 to %d", strings.ToLower(errs[0].Field()), maxSide))
		return p, false
	} else if err != nil {
		panic(err) // only a bad struct tag gets here
	}
	return p, true
}

func (p sizeParams) set() bool   { return p.Width != nil || p.Height != nil }
func (p sizeParams) width() int  { return deref(p.Width) }
func (p sizeParams) height() int { return deref(p.Height) }

func deref(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

// query is the size as a query string ("?width=200"), or "" when no size was given.
func (p sizeParams) query() string {
	v := url.Values{}
	if p.Width != nil {
		v.Set("width", strconv.Itoa(*p.Width))
	}
	if p.Height != nil {
		v.Set("height", strconv.Itoa(*p.Height))
	}
	if len(v) == 0 {
		return ""
	}
	return "?" + v.Encode()
}

// Serves a file from the built site; false if there is no such file (directories are never listed).
func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) bool {
	p := r.URL.Path
	if p == "/" {
		p = "/index.html"
	}
	f, err := s.static.Open(p) // http.Dir rejects paths that escape the folder
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}
	h := w.Header()
	// stale-while-revalidate: show the cached copy instantly, fetch a fresh one in the background.
	switch {
	case strings.HasPrefix(p, "/assets/"): // names carry a content hash: an edited file needs a new name
		h.Set("Cache-Control", immutable)
	case p == "/favicon.svg" || p == "/apple-touch-icon.png":
		h.Set("Cache-Control", "public, max-age=604800, stale-while-revalidate=2592000")
	case p == "/robots.txt" || p == "/sitemap.xml":
		h.Set("Cache-Control", "public, max-age=86400")
	default:
		h.Set("Cache-Control", "public, max-age=300, stale-while-revalidate=604800")
	}
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
	return true
}
