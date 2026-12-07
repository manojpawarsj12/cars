// Package server serves the JSON API, the images and the page.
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

type Server struct {
	cats      []catalog.Cat
	byFile    map[string]catalog.Cat
	imageBase string
	origin    string
	csp       string
	static    http.Dir
	images    string
	log       *slog.Logger
	resizer   *resize.Pool
	router    chi.Router
}

// New returns the site's handler. siteURL has no trailing slash.
func New(cats []catalog.Cat, siteURL, imageBase, staticDir, imagesDir string, logger *slog.Logger) *Server {
	if imageBase == "" {
		imageBase = siteURL + "/images"
	}
	s := &Server{
		cats:      cats,
		byFile:    make(map[string]catalog.Cat, len(cats)),
		imageBase: strings.TrimSuffix(imageBase, "/"),
		origin:    siteURL + "/images",
		static:    http.Dir(staticDir),
		images:    imagesDir,
		log:       logger,
		resizer:   resize.NewPool(runtime.NumCPU()),
		// Scripts and styles from this site only; images from any https host.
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

// Originals redirect to the CDN; resized copies to this server, the only one that resizes.
func (s *Server) redirectURL(c catalog.Cat, size sizeParams) string {
	if !size.set() {
		return s.imageURL(c)
	}
	return s.origin + "/" + url.PathEscape(c.File) + size.query()
}

func (s *Server) toJSON(c catalog.Cat) catOut {
	return catOut{ID: c.ID, Type: c.Type, Size: c.Size, URL: s.imageURL(c)}
}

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

func apiError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, "no-store", map[string]string{"error": msg})
}

func redirect(w http.ResponseWriter, location string, status int, cacheControl string) {
	cors(w.Header())
	w.Header().Set("Location", location)
	w.Header().Set("Cache-Control", cacheControl)
	w.WriteHeader(status)
}

func (s *Server) errorPage(w http.ResponseWriter, status int) {
	w.Header().Set("Cache-Control", "no-store")
	page, err := os.ReadFile(filepath.Join(string(s.static), strconv.Itoa(status)+".html"))
	if err != nil {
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
	headers := secure.New(secure.Options{
		ContentSecurityPolicy:   s.csp,
		ContentTypeNosniff:      true,
		FrameDeny:               true,
		ReferrerPolicy:          "strict-origin-when-cross-origin",
		PermissionsPolicy:       "camera=(), microphone=(), geolocation=(), payment=(), usb=()",
		CrossOriginOpenerPolicy: "same-origin",
		STSSeconds:              31536000,
		STSIncludeSubdomains:    true,
		ForceSTSHeader:          true, // TLS ends at Traefik.
	})
	r.Use(s.logRequests, headers.Handler, onlyGetHead, middleware.GetHead)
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
			writeJSON(w, 200, immutable, s.toJSON(c))
		}
	})
	r.Get("/cats/random", func(w http.ResponseWriter, r *http.Request) {
		if size, ok := parseSize(w, r.URL.Query()); ok {
			redirect(w, s.redirectURL(s.cats[rand.IntN(len(s.cats))], size), 302, "no-store")
		}
	})
	r.Get("/cats/{id}", func(w http.ResponseWriter, r *http.Request) {
		if c, ok := s.findCat(w, chi.URLParam(r, "id")); ok {
			if size, ok := parseSize(w, r.URL.Query()); ok {
				redirect(w, s.redirectURL(c, size), 301, immutable)
			}
		}
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if isAPI(r.URL.Path) {
			apiError(w, 404, "unknown endpoint; see the endpoint list at /")
		} else if !s.serveStatic(w, r) {
			s.errorPage(w, 404)
		}
	})
	return r
}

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

// logRequests recovers panics as 500s and logs 4xx/5xx responses and resize requests.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		start := time.Now()
		w := middleware.NewWrapResponseWriter(rw, r.ProtoMajor)
		var panicked any
		defer func() {
			if panicked = recover(); panicked != nil {
				if isAPI(r.URL.Path) {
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
	// Pages change only when memes are added.
	writeJSON(w, 200, "public, max-age=3600, stale-while-revalidate=604800",
		map[string]any{"total": len(s.cats), "page": page, "limit": limit, "cats": out})
}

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

// serveImage serves only files listed in cats.json.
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
	w.Header().Set("Cache-Control", immutable)
	if !size.set() {
		w.Header().Set("Content-Type", c.Type)
		http.ServeContent(w, r, c.File, st.ModTime(), f)
		return
	}
	// Resized copies aren't stored; Cloudflare caches them.
	data, contentType, err := s.resizer.Resize(r.Context(), path, size.width(), size.height())
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		// e.g. animated WebP, which can't be decoded: send the original instead.
		s.log.Warn("resize failed, sent the original", "file", c.File, "err", err)
		w.Header().Set("Content-Type", c.Type)
		http.ServeContent(w, r, c.File, st.ModTime(), f)
		return
	}
	w.Header().Set("Content-Type", contentType)
	http.ServeContent(w, r, c.File, st.ModTime(), bytes.NewReader(data))
}

const maxSide = 4000

var validate = validator.New(validator.WithRequiredStructEnabled())

// sizeParams holds ?width= and ?height=. One keeps the aspect ratio; both set the exact size.
type sizeParams struct {
	Width  *int `validate:"omitempty,min=1,max=4000"`
	Height *int `validate:"omitempty,min=1,max=4000"`
}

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
		panic(err) // unreachable unless a struct tag is wrong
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

// serveStatic serves a file from web/; false if there is none.
func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) bool {
	p := r.URL.Path
	if p == "/" {
		p = "/index.html"
	}
	f, err := s.static.Open(p) // http.Dir rejects paths outside the folder
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}
	h := w.Header()
	switch {
	case strings.HasPrefix(p, "/assets/"):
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
