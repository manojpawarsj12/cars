// Cat memes server for a VPS: the JSON API, the image origin and the built page (Vite's dist/).
// The image list is the embedded cats.json. Images are served from IMAGES_DIR at /images/{file};
// a CDN in front of this server caches them, and every miss is read from those local files.
// If IMAGE_BASE_URL is set, API URLs point there (a CDN pull zone); otherwise at SITE_URL/images.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed cats.json
var catsJSON []byte

type cat struct {
	ID   int    `json:"id"`
	File string `json:"file"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

type catOut struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

const immutable = "public, max-age=31536000, immutable"

var wholeNum = regexp.MustCompile(`^\d{1,9}$`)

type server struct {
	cats      []cat
	byFile    map[string]cat
	imageBase string // no trailing slash
	csp       string
	static    http.Dir
	images    string
	ipHeader  string // trusted header carrying the client IP (set by the CDN/proxy), or "" for the socket address
	limiter   *limiter
}

func main() {
	site, err := url.Parse(os.Getenv("SITE_URL"))
	if err != nil || (site.Scheme != "https" && site.Scheme != "http") || site.Host == "" {
		log.Fatal("SITE_URL must be the site's public address, e.g. https://cats.example.com")
	}
	siteURL := strings.TrimSuffix(site.String(), "/")
	s, err := newServer(catsJSON, siteURL, os.Getenv("IMAGE_BASE_URL"), env("STATIC_DIR", "dist"), env("IMAGES_DIR", "archive/cats_from_memes"))
	if err != nil {
		log.Fatal(err)
	}
	s.ipHeader = os.Getenv("CLIENT_IP_HEADER")

	srv := &http.Server{
		Addr:              env("ADDR", ":8080"),
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	log.Printf("serving %d cats on %s, images at %s", len(s.cats), srv.Addr, s.imageBase)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func newServer(data []byte, siteURL, imageBase, staticDir, imagesDir string) (*server, error) {
	var cats []cat
	if err := json.Unmarshal(data, &cats); err != nil {
		return nil, fmt.Errorf("cats.json: %w", err)
	}
	if imageBase == "" {
		imageBase = siteURL + "/images"
	}
	s := &server{
		cats:      cats,
		byFile:    make(map[string]cat, len(cats)),
		imageBase: strings.TrimSuffix(imageBase, "/"),
		static:    http.Dir(staticDir),
		images:    imagesDir,
		limiter:   newLimiter(100, time.Minute),
		// Only this site's own scripts and styles run; images may come from any https host (the CDN),
		// and the code examples' Run button may call SITE_URL.
		csp: "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' https: data:; connect-src 'self' " + siteURL +
			"; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; upgrade-insecure-requests",
	}
	for _, c := range cats {
		s.byFile[c.File] = c
	}
	return s, nil
}

func (s *server) imageURL(c cat) string { return s.imageBase + "/" + url.PathEscape(c.File) }

func (s *server) toJSON(c cat) catOut {
	return catOut{ID: c.ID, Type: c.Type, Size: c.Size, URL: s.imageURL(c)}
}

// Public, read-only API: any site may call it. nosniff stops browsers guessing other content types.
func cors(h http.Header) {
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("X-Content-Type-Options", "nosniff")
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
func (s *server) errorPage(w http.ResponseWriter, status int) {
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
	s.securityHeaders(w.Header())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(page)
}

func isAPI(p string) bool { return strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/cats/") }

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if err := recover(); err != nil {
			// Log the details; never send them to the client.
			log.Printf("unhandled error %s %s: %v", r.Method, r.URL.Path, err)
			if isAPI(r.URL.Path) {
				apiError(w, 500, "internal server error")
			} else {
				s.errorPage(w, 500)
			}
		}
	}()
	s.handle(w, r)
}

func (s *server) handle(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		apiError(w, 405, "only GET and HEAD are supported")
		return
	}
	if p == "/healthz" {
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("ok"))
		return
	}
	if strings.HasPrefix(p, "/images/") {
		s.serveImage(w, r, strings.TrimPrefix(p, "/images/"))
		return
	}
	if !isAPI(p) {
		if !s.serveStatic(w, r) {
			s.errorPage(w, 404)
		}
		return
	}

	if key := clientKey(r, s.ipHeader); key != "" && !s.limiter.allow(key, time.Now()) {
		w.Header().Set("Retry-After", "60")
		apiError(w, 429, "too many requests: the limit is 100 a minute, try again shortly")
		return
	}

	switch {
	case p == "/api/cats": // A page of cats: /api/cats?page=1&limit=24 (limit 1..100).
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
	case p == "/api/cats/random":
		writeJSON(w, 200, "no-store", s.toJSON(s.cats[rand.IntN(len(s.cats))]))
	case p == "/cats/random":
		redirect(w, s.imageURL(s.cats[rand.IntN(len(s.cats))]), 302, "no-store")
	case strings.HasPrefix(p, "/api/cats/") && !strings.Contains(p[len("/api/cats/"):], "/"):
		if c, ok := s.findCat(w, p[len("/api/cats/"):]); ok {
			writeJSON(w, 200, immutable, s.toJSON(c)) // A cat's ID and data never change.
		}
	case strings.HasPrefix(p, "/cats/") && !strings.Contains(p[len("/cats/"):], "/"):
		if c, ok := s.findCat(w, p[len("/cats/"):]); ok {
			redirect(w, s.imageURL(c), 301, immutable) // An image never changes, so its redirect is cached forever.
		}
	default:
		apiError(w, 404, "unknown endpoint; see the endpoint list at /")
	}
}

// Parses a cat id, writing a 400/404 error when it is bad.
func (s *server) findCat(w http.ResponseWriter, raw string) (cat, bool) {
	if !wholeNum.MatchString(raw) {
		apiError(w, 400, "id must be a positive whole number, e.g. /cats/42")
		return cat{}, false
	}
	id, _ := strconv.Atoi(raw)
	if id < 1 || id > len(s.cats) {
		apiError(w, 404, fmt.Sprintf("no cat with id %d; ids run from 1 to %d", id, len(s.cats)))
		return cat{}, false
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
func (s *server) serveImage(w http.ResponseWriter, r *http.Request, file string) {
	c, ok := s.byFile[file]
	if !ok {
		apiError(w, 404, "no such image")
		return
	}
	f, err := os.Open(filepath.Join(s.images, c.File))
	if err != nil {
		log.Printf("image %s listed in cats.json but unreadable: %v", c.File, err)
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
	w.Header().Set("Content-Type", c.Type)
	w.Header().Set("Cache-Control", immutable)
	http.ServeContent(w, r, c.File, st.ModTime(), f)
}

func (s *server) securityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", s.csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
}

// Serves a file from the built site; false if there is no such file (directories are never listed).
func (s *server) serveStatic(w http.ResponseWriter, r *http.Request) bool {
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
	s.securityHeaders(h)
	// stale-while-revalidate: show the cached copy instantly, fetch a fresh one in the background.
	switch {
	case strings.HasPrefix(p, "/assets/"): // Vite puts a content hash in these names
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

// The rate-limit key: the client IP, with one IPv6 user's whole /64 counted together.
func clientKey(r *http.Request, header string) string {
	raw := ""
	if header != "" {
		raw, _, _ = strings.Cut(r.Header.Get(header), ",") // X-Forwarded-For: client, proxy1, ...
	} else {
		raw, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	if ip.Is6() && !ip.Is4In6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.Unmap().String()
}

// Fixed-window counter: at most `limit` requests per key per window.
// shortcut: in memory, so it is per process and resets on restart; move to Redis if you run several instances.
type limiter struct {
	mu     sync.Mutex
	limit  int
	period time.Duration
	start  time.Time
	counts map[string]int
}

func newLimiter(limit int, period time.Duration) *limiter {
	return &limiter{limit: limit, period: period, counts: map[string]int{}}
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.start) >= l.period {
		l.start = now
		clear(l.counts) // also keeps memory bounded to one window's clients
	}
	l.counts[key]++
	return l.counts[key] <= l.limit
}
