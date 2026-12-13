// Package server serves the JSON API, the images and the page.
// The API is declared with Huma, which validates requests and generates the OpenAPI spec
// (/openapi.json) and the Swagger UI (/docs) from the Go types below.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"catmemes/internal/catalog"
	"catmemes/internal/resize"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/unrolled/secure"
)

const (
	immutable = "public, max-age=31536000, immutable"
	repoURL   = "https://github.com/manojpawarsj12/cars"
)

// Pages rendered as templates with the site's address; everything else in web/ is served as is.
var templated = map[string]string{"/": "index.html", "/robots.txt": "robots.txt", "/sitemap.xml": "sitemap.xml"}

type Server struct {
	cats      []catalog.Cat
	byFile    map[string]catalog.Cat
	byCat     map[string][]catalog.Cat
	byBreed   map[string][]catalog.Cat
	breeds    []string // sorted
	imageBase string
	origin    string
	csp       string
	static    fs.FS             // web/: the page's HTML, CSS, JS and icons
	files     http.Handler      // serves static
	pages     map[string][]byte // templated pages, rendered once at start
	started   time.Time
	images    string
	log       *slog.Logger
	resizer   *resize.Pool
	router    chi.Router
}

// New returns the site's handler. siteURL has no trailing slash.
func New(cats []catalog.Cat, siteURL, imageBase, staticDir, imagesDir string, logger *slog.Logger) (*Server, error) {
	if imageBase == "" {
		imageBase = siteURL + "/images"
	}
	s := &Server{
		cats:      cats,
		byFile:    make(map[string]catalog.Cat, len(cats)),
		byCat:     map[string][]catalog.Cat{},
		byBreed:   map[string][]catalog.Cat{},
		imageBase: strings.TrimSuffix(imageBase, "/"),
		origin:    siteURL + "/images",
		static:    os.DirFS(staticDir),
		started:   time.Now(),
		images:    imagesDir,
		log:       logger,
		resizer:   resize.NewPool(runtime.NumCPU()),
		// Scripts and styles from this site and jsDelivr (Pico, highlight.js); images from any https host.
		// /docs replaces this with Huma's own policy for Swagger UI.
		csp: "default-src 'self'; script-src 'self' https://cdn.jsdelivr.net; style-src 'self' https://cdn.jsdelivr.net; img-src 'self' https: data:; connect-src 'self' " + siteURL +
			"; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; upgrade-insecure-requests",
	}
	for _, c := range cats {
		s.byFile[c.File] = c
		s.byCat[c.Category] = append(s.byCat[c.Category], c)
		if c.Breed != "" {
			s.byBreed[c.Breed] = append(s.byBreed[c.Breed], c)
		}
	}
	for b := range s.byBreed {
		s.breeds = append(s.breeds, b)
	}
	slices.Sort(s.breeds)
	s.pages = make(map[string][]byte, len(templated))
	for urlPath, file := range templated {
		t, err := template.ParseFS(s.static, file)
		if err != nil {
			return nil, err
		}
		var b bytes.Buffer
		if err := t.Execute(&b, struct{ SiteURL string }{siteURL}); err != nil {
			return nil, fmt.Errorf("render %s: %w", file, err)
		}
		s.pages[urlPath] = b.Bytes()
	}
	s.files = http.FileServerFS(s.static)
	s.router = s.routes(siteURL)
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.router.ServeHTTP(w, r) }

// ---- API types; their tags become the OpenAPI spec.

type catOut struct {
	ID       int    `json:"id" example:"42"`
	Category string `json:"category" example:"photos" doc:"memes, photos or submitted; see /api/categories"`
	Breed    string `json:"breed,omitempty" example:"maine-coon" doc:"The breed, for photos labelled with one; see /api/breeds"`
	Type     string `json:"type" example:"image/jpeg" doc:"The image's MIME type"`
	Size     int64  `json:"size" example:"22406" doc:"File size in bytes"`
	URL      string `json:"url" format:"uri" doc:"Direct link to the original image"`
}

type catResponse struct {
	CacheControl string `header:"Cache-Control"`
	Body         catOut
}

type listResponse struct {
	CacheControl string `header:"Cache-Control"`
	Body         listBody
}

type listBody struct {
	Total int      `json:"total" doc:"Number of cats in the collection (or category)"`
	Page  int      `json:"page"`
	Limit int      `json:"limit"`
	Cats  []catOut `json:"cats"`
}

type catsResponse struct {
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		Cats []catOut `json:"cats"`
	}
}

type categoriesResponse struct {
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		Categories []categoryOut `json:"categories"`
	}
}

type categoryOut struct {
	Name        string `json:"name" example:"memes"`
	Description string `json:"description"`
	Count       int    `json:"count" example:"2337" doc:"Number of cats in this category"`
}

var categoryInfo = map[string]string{
	"memes":     "Cat memes, from the Kaggle and Hugging Face meme datasets",
	"photos":    "Photos of cats, most labelled with a breed",
	"submitted": "Cats added to this collection by contributors",
}

type breedsResponse struct {
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		Breeds []breedOut `json:"breeds"`
	}
}

type breedOut struct {
	Name        string `json:"name" example:"maine-coon"`
	Description string `json:"description,omitempty" doc:"A short, silly description of the breed"`
	Count       int    `json:"count" example:"368" doc:"Number of photos of this breed"`
}

// BreedParam is the {breed} of a breed, as /api/breeds names it.
type BreedParam struct {
	Breed string `path:"breed" pattern:"^[a-z]+(-[a-z]+)*$" maxLength:"50" example:"maine-coon"`
}

// PageParams is ?page= and ?limit=.
type PageParams struct {
	Page  int `query:"page" default:"1" minimum:"1" maximum:"1000000000"`
	Limit int `query:"limit" default:"24" minimum:"1" maximum:"100"`
}

// CategoryParam is the {name} of a category.
type CategoryParam struct {
	Name string `path:"name" enum:"memes,photos,submitted" example:"memes"`
}

type redirectResponse struct {
	Status       int
	Location     string `header:"Location" doc:"The image's address"`
	CacheControl string `header:"Cache-Control"`
}

type IDParam struct {
	ID int `path:"id" minimum:"1" example:"42"`
}

// SizeParams (exported: Huma reads params only from exported embedded structs) holds ?width= and ?height=; 0 means not given. One keeps the aspect ratio; both set the exact size.
type SizeParams struct {
	Width  int `query:"width" minimum:"1" maximum:"4000" doc:"Resize to this width in pixels. With only one of width and height the shape is kept; with both the image is stretched to exactly that size. WebP comes back as PNG, an animated GIF as its first frame."`
	Height int `query:"height" minimum:"1" maximum:"4000" doc:"Resize to this height in pixels; see width."`
}

func (p SizeParams) set() bool { return p.Width > 0 || p.Height > 0 }

func (p SizeParams) query() string {
	v := url.Values{}
	if p.Width > 0 {
		v.Set("width", strconv.Itoa(p.Width))
	}
	if p.Height > 0 {
		v.Set("height", strconv.Itoa(p.Height))
	}
	if len(v) == 0 {
		return ""
	}
	return "?" + v.Encode()
}

// apiError is the body of every API error: {"error": "..."}.
type apiError struct {
	status  int
	Message string `json:"error" example:"no cat with id 99999; ids run from 1 to 3587"`
}

func (e *apiError) Error() string           { return e.Message }
func (e *apiError) GetStatus() int          { return e.status }
func (e *apiError) GetHeaders() http.Header { return http.Header{"Cache-Control": {"no-store"}} }

func init() {
	// Huma's errors in this API's shape; a bad parameter is a 400 naming it, not Huma's 422.
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		if status == http.StatusUnprocessableEntity {
			status = http.StatusBadRequest
		}
		if len(errs) > 0 && errs[0] != nil {
			msg = errs[0].Error()
			if d, ok := errs[0].(huma.ErrorDetailer); ok {
				detail := d.ErrorDetail()
				_, name, _ := strings.Cut(detail.Location, ".") // "query.limit" -> "limit"
				msg = name + ": " + detail.Message
			}
		}
		return &apiError{status: status, Message: msg}
	}
}

// ---- Routes

func (s *Server) routes(siteURL string) chi.Router {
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
	r.Use(s.logRequests, headers.Handler, onlyGetHead, middleware.GetHead, cors)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("ok"))
	})
	s.registerAPI(humachi.New(r, s.apiConfig(siteURL)))
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if isAPI(r.URL.Path) {
			writeError(w, 404, "unknown endpoint; see the API docs at /docs")
			return
		}
		// Browsers revalidate every file (304 when unchanged), so a deploy shows up on the next load.
		w.Header().Set("Cache-Control", "no-cache")
		if page, ok := s.pages[r.URL.Path]; ok {
			http.ServeContent(w, r, templated[r.URL.Path], s.started, bytes.NewReader(page))
		} else if s.isFile(r.URL.Path) {
			s.files.ServeHTTP(w, r)
		} else {
			s.errorPage(w, 404)
		}
	})
	return r
}

func (s *Server) apiConfig(siteURL string) huma.Config {
	config := huma.DefaultConfig("Cat Images & Memes API", "1.0")
	config.CreateHooks = nil // no $schema field or Link header in responses
	config.DocsRenderer = huma.DocsRendererSwaggerUI
	config.Servers = []*huma.Server{{URL: siteURL}}
	config.Info.Description = "Free cat images and cat memes. No sign-up or API key; CORS is open. " +
		"A cat's id and image never change, so links are safe to save. " +
		"Each IP address may make about 120 API requests a minute and 30 resized-image requests a minute; " +
		"over that you get status 429 with a Retry-After header."
	config.Info.License = &huma.License{Name: "MIT (code); images under their datasets' licences", URL: repoURL + "#dataset-sources"}
	config.OpenAPI.ExternalDocs = &huma.ExternalDocs{Description: "Source code, and running your own copy", URL: repoURL}
	config.OpenAPI.Tags = []*huma.Tag{
		{Name: "JSON", Description: "Cats as JSON"},
		{Name: "Categories", Description: "Cats grouped by the dataset they came from"},
		{Name: "Breeds", Description: "Photos labelled with a breed"},
		{Name: "Images", Description: "Image links that work in an <img> tag"},
	}
	return config
}

func (s *Server) registerAPI(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "randomCat", Method: http.MethodGet, Path: "/api/cats/random",
		Summary: "A random cat", Tags: []string{"JSON"},
	}, func(_ context.Context, _ *struct{}) (*catResponse, error) {
		return &catResponse{CacheControl: "no-store", Body: s.toJSON(s.randomCat())}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getCat", Method: http.MethodGet, Path: "/api/cats/{id}",
		Summary: "One cat by id", Tags: []string{"JSON"},
	}, func(_ context.Context, in *IDParam) (*catResponse, error) {
		c, err := s.cat(in.ID)
		if err != nil {
			return nil, err
		}
		return &catResponse{CacheControl: immutable, Body: s.toJSON(c)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listCats", Method: http.MethodGet, Path: "/api/cats",
		Summary: "A page of cats, in id order", Tags: []string{"JSON"},
	}, func(_ context.Context, in *PageParams) (*listResponse, error) {
		return s.page(s.cats, *in), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "randomCats", Method: http.MethodGet, Path: "/api/cats/random/{count}",
		Summary: "Several random cats, no repeats", Tags: []string{"JSON"},
		Description: "Up to 50 different cats in random order.",
	}, func(_ context.Context, in *struct {
		Count int `path:"count" minimum:"1" maximum:"50" example:"3"`
	}) (*catsResponse, error) {
		out := &catsResponse{CacheControl: "no-store"}
		out.Body.Cats = make([]catOut, 0, in.Count)
		for _, i := range rand.Perm(len(s.cats))[:min(in.Count, len(s.cats))] {
			out.Body.Cats = append(out.Body.Cats, s.toJSON(s.cats[i]))
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listCategories", Method: http.MethodGet, Path: "/api/categories",
		Summary: "The categories and how many cats each has", Tags: []string{"Categories"},
	}, func(_ context.Context, _ *struct{}) (*categoriesResponse, error) {
		out := &categoriesResponse{CacheControl: "public, max-age=3600"}
		out.Body.Categories = []categoryOut{}
		for _, name := range catalog.Categories {
			if n := len(s.byCat[name]); n > 0 {
				out.Body.Categories = append(out.Body.Categories, categoryOut{name, categoryInfo[name], n})
			}
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listCategory", Method: http.MethodGet, Path: "/api/categories/{name}",
		Summary: "A page of one category's cats, in id order", Tags: []string{"Categories"},
	}, func(_ context.Context, in *struct {
		CategoryParam
		PageParams
	}) (*listResponse, error) {
		pool, err := s.category(in.Name)
		if err != nil {
			return nil, err
		}
		return s.page(pool, in.PageParams), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "randomInCategory", Method: http.MethodGet, Path: "/api/categories/{name}/random",
		Summary: "A random cat from one category", Tags: []string{"Categories"},
	}, func(_ context.Context, in *CategoryParam) (*catResponse, error) {
		pool, err := s.category(in.Name)
		if err != nil {
			return nil, err
		}
		return &catResponse{CacheControl: "no-store", Body: s.toJSON(pool[rand.IntN(len(pool))])}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listBreeds", Method: http.MethodGet, Path: "/api/breeds",
		Summary: "The breeds, a silly description of each, and how many photos each has", Tags: []string{"Breeds"},
	}, func(_ context.Context, _ *struct{}) (*breedsResponse, error) {
		out := &breedsResponse{CacheControl: "public, max-age=3600"}
		out.Body.Breeds = make([]breedOut, 0, len(s.breeds))
		for _, b := range s.breeds {
			out.Body.Breeds = append(out.Body.Breeds, breedOut{b, breedInfo[b], len(s.byBreed[b])})
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listBreed", Method: http.MethodGet, Path: "/api/breeds/{breed}",
		Summary: "A page of one breed's photos, in id order", Tags: []string{"Breeds"},
	}, func(_ context.Context, in *struct {
		BreedParam
		PageParams
	}) (*listResponse, error) {
		pool, err := s.breed(in.Breed)
		if err != nil {
			return nil, err
		}
		return s.page(pool, in.PageParams), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "randomOfBreed", Method: http.MethodGet, Path: "/api/breeds/{breed}/random",
		Summary: "A random photo of one breed", Tags: []string{"Breeds"},
	}, func(_ context.Context, in *BreedParam) (*catResponse, error) {
		pool, err := s.breed(in.Breed)
		if err != nil {
			return nil, err
		}
		return &catResponse{CacheControl: "no-store", Body: s.toJSON(pool[rand.IntN(len(pool))])}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "randomImage", Method: http.MethodGet, Path: "/cats/random", DefaultStatus: http.StatusFound,
		Summary: "Redirect to a random image", Tags: []string{"Images"},
	}, func(_ context.Context, in *SizeParams) (*redirectResponse, error) {
		return &redirectResponse{Status: http.StatusFound, Location: s.redirectURL(s.randomCat(), *in), CacheControl: "no-store"}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getImage", Method: http.MethodGet, Path: "/cats/{id}", DefaultStatus: http.StatusMovedPermanently,
		Summary: "Redirect to one cat's image", Tags: []string{"Images"},
	}, func(_ context.Context, in *struct {
		IDParam
		SizeParams
	}) (*redirectResponse, error) {
		c, err := s.cat(in.ID)
		if err != nil {
			return nil, err
		}
		return &redirectResponse{Status: http.StatusMovedPermanently, Location: s.redirectURL(c, in.SizeParams), CacheControl: immutable}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "imageFile", Method: http.MethodGet, Path: "/images/{file}",
		Summary: "The image file", Tags: []string{"Images"},
		Description: "Where `/cats/{id}` redirects to. With `width` or `height` it is resized on this server.",
		Responses: map[string]*huma.Response{"200": {
			Description: "The image: JPEG, PNG, GIF or WebP",
			Content:     map[string]*huma.MediaType{"image/*": {}},
		}},
	}, func(_ context.Context, in *struct {
		File string `path:"file" example:"42.jpg"`
		SizeParams
	}) (*huma.StreamResponse, error) {
		c, ok := s.byFile[in.File] // only files listed in cats.json
		if !ok {
			return nil, huma.Error404NotFound("no such image")
		}
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			r, w := humachi.Unwrap(ctx)
			s.serveImage(w, r, c, in.SizeParams)
		}}, nil
	})
}

func (s *Server) randomCat() catalog.Cat { return s.cats[rand.IntN(len(s.cats))] }

func (s *Server) cat(id int) (catalog.Cat, error) {
	if id < 1 || id > len(s.cats) {
		return catalog.Cat{}, huma.Error404NotFound(fmt.Sprintf("no cat with id %d; ids run from 1 to %d", id, len(s.cats)))
	}
	return s.cats[id-1], nil
}

func (s *Server) category(name string) ([]catalog.Cat, error) {
	pool := s.byCat[name]
	if len(pool) == 0 {
		return nil, huma.Error404NotFound(fmt.Sprintf("no cats in category %s yet", name))
	}
	return pool, nil
}

func (s *Server) breed(name string) ([]catalog.Cat, error) {
	pool := s.byBreed[name]
	if len(pool) == 0 {
		return nil, huma.Error404NotFound(fmt.Sprintf("no breed %s; see /api/breeds for the list", name))
	}
	return pool, nil
}

func (s *Server) page(pool []catalog.Cat, p PageParams) *listResponse {
	out := &listResponse{CacheControl: "public, max-age=3600, stale-while-revalidate=604800"} // pages change only when cats are added
	out.Body = listBody{Total: len(pool), Page: p.Page, Limit: p.Limit, Cats: []catOut{}}
	for i := (p.Page - 1) * p.Limit; i < len(pool) && i < p.Page*p.Limit; i++ {
		out.Body.Cats = append(out.Body.Cats, s.toJSON(pool[i]))
	}
	return out
}

func (s *Server) imageURL(c catalog.Cat) string { return s.imageBase + "/" + url.PathEscape(c.File) }

// Originals redirect to the CDN; resized copies to this server, the only one that resizes.
func (s *Server) redirectURL(c catalog.Cat, size SizeParams) string {
	if !size.set() {
		return s.imageURL(c)
	}
	return s.origin + "/" + url.PathEscape(c.File) + size.query()
}

func (s *Server) toJSON(c catalog.Cat) catOut {
	return catOut{ID: c.ID, Category: c.Category, Breed: c.Breed, Type: c.Type, Size: c.Size, URL: s.imageURL(c)}
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request, c catalog.Cat, size SizeParams) {
	path := filepath.Join(s.images, c.File)
	f, err := os.Open(path)
	if err != nil {
		s.log.Error("image listed in cats.json but unreadable", "file", c.File, "err", err)
		writeError(w, 404, "no such image")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeError(w, 500, "internal server error")
		return
	}
	w.Header().Set("Cache-Control", immutable)
	if !size.set() {
		w.Header().Set("Content-Type", c.Type)
		http.ServeContent(w, r, c.File, st.ModTime(), f)
		return
	}
	// Resized copies aren't stored; Cloudflare caches them.
	data, contentType, err := s.resizer.Resize(r.Context(), path, size.Width, size.Height)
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

// ---- Plumbing outside Huma: errors from middleware, error pages, static files

func isAPI(p string) bool { return strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/cats/") }

// cors opens the API and images to any website.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPI(r.URL.Path) || strings.HasPrefix(r.URL.Path, "/images/") {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		next.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(apiError{Message: msg})
}

func (s *Server) errorPage(w http.ResponseWriter, status int) {
	w.Header().Set("Cache-Control", "no-store")
	page, err := fs.ReadFile(s.static, strconv.Itoa(status)+".html")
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

func onlyGetHead(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, 405, "only GET and HEAD are supported")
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
					writeError(w, 500, "internal server error")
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

// isFile reports whether urlPath is a file in web/, or a folder with an index.html; folders are never listed.
func (s *Server) isFile(urlPath string) bool {
	name := strings.TrimPrefix(path.Clean(urlPath), "/")
	if name == "" {
		name = "."
	}
	st, err := fs.Stat(s.static, name)
	if err == nil && st.IsDir() {
		st, err = fs.Stat(s.static, path.Join(name, "index.html"))
	}
	return err == nil && !st.IsDir()
}
