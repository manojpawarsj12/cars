// Package catalog reads and builds cats.json and validates submitted images.
package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func Parse(data []byte) ([]Cat, error) {
	var cats []Cat
	if err := json.Unmarshal(data, &cats); err != nil {
		return nil, fmt.Errorf("cats.json: %w", err)
	}
	return cats, nil
}

const maxBytes = 5 * 1024 * 1024

var types = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp"}

// Magic bytes, so a renamed non-image is rejected.
var magic = map[string]func([]byte) bool{
	"image/jpeg": func(b []byte) bool { return bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) },
	"image/png":  func(b []byte) bool { return bytes.HasPrefix(b, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) },
	"image/gif":  func(b []byte) bool { return bytes.HasPrefix(b, []byte("GIF8")) },
	"image/webp": func(b []byte) bool { return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" },
}

// Cat is one image; its ID is its 1-based position in cats.json.
type Cat struct {
	ID       int    `json:"id"`
	File     string `json:"file"`
	Type     string `json:"type"`
	Size     int64  `json:"size"`
	Category string `json:"category"`
	Breed    string `json:"breed,omitempty"`
	Coat     string `json:"coat,omitempty"` // a coat colour or pattern, for photos labelled with one instead of a breed
}

var digits = regexp.MustCompile(`\d+`)

func Num(name string) int {
	n, err := strconv.Atoi(digits.FindString(name))
	if err != nil {
		return 0
	}
	return n
}

func typeOf(name string) string { return types[strings.ToLower(filepath.Ext(name))] }

// Manifest lists dir's images in file-name order, so IDs stay stable as files are appended.
// Category and breed come from labels, by file name; a file without one is "submitted".
func Manifest(dir string, labels map[string]Cat) ([]Cat, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []os.DirEntry
	for _, e := range entries {
		if typeOf(e.Name()) != "" && e.Type().IsRegular() {
			files = append(files, e)
		}
	}
	slices.SortFunc(files, func(a, b os.DirEntry) int {
		if d := Num(a.Name()) - Num(b.Name()); d != 0 {
			return d
		}
		return strings.Compare(a.Name(), b.Name())
	})
	cats := make([]Cat, len(files))
	for i, f := range files {
		info, err := f.Info()
		if err != nil {
			return nil, err
		}
		l := labels[f.Name()]
		if l.Category == "" {
			l.Category = "submitted"
		}
		cats[i] = Cat{ID: i + 1, File: f.Name(), Type: typeOf(f.Name()), Size: info.Size(), Category: l.Category, Breed: l.Breed, Coat: l.Coat}
	}
	return cats, nil
}

// Check returns problems with the files in dir; empty means all are valid.
func Check(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, e := range entries {
		f := e.Name()
		if f == ".gitkeep" {
			continue
		}
		t := typeOf(f)
		if t == "" {
			problems = append(problems, f+": only .jpg, .jpeg, .png, .gif and .webp are accepted")
			continue
		}
		info, err := os.Stat(filepath.Join(dir, f))
		if err != nil {
			return nil, err
		}
		if info.Size() > maxBytes {
			problems = append(problems, fmt.Sprintf("%s: %.1f MB, the limit is 5 MB", f, float64(info.Size())/1048576))
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			return nil, err
		}
		if !magic[t](b) {
			problems = append(problems, fmt.Sprintf("%s: not a real %s file", f, t))
		}
	}
	return problems, nil
}

// Categories, in the order the API lists them.
var Categories = []string{"memes", "photos", "submitted"}

var slug = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)

// Slug turns a dataset's breed folder name into the API's breed name:
// "maine_coon_cat" and "Maine Coon Cat" are both "maine-coon". It returns "" if letters a-z don't spell it.
func Slug(name string) string {
	f := strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(strings.ToLower(name)))
	if len(f) > 1 && f[len(f)-1] == "cat" {
		f = f[:len(f)-1]
	}
	s := strings.Join(f, "-")
	if !slug.MatchString(s) {
		return ""
	}
	return s
}

// One mapping for every dataset's labels. A label in sameAs is another name for a breed or coat;
// a label in coats is a coat colour or pattern, not a breed; anything else is a breed of that name.
var sameAs = map[string]string{
	"canadian-hairless": "sphynx",             // the Sphynx's original name
	"applehead-siamese": "siamese",            // the traditional Siamese type
	"oriental-tabby":    "oriental-shorthair", // an Oriental Shorthair with a tabby coat
	"tiger":             "tabby",              // shelters' word for a striped tabby
}

var coats = map[string]bool{
	"calico": true, "dilute-calico": true, "tortoiseshell": true, "dilute-tortoiseshell": true,
	"torbie": true, "tuxedo": true, "tabby": true, "silver": true, "chinchilla": true,
}

// Label sorts a dataset label (already a Slug) into a breed or a coat.
func Label(slug string) (breed, coat string) {
	if s, ok := sameAs[slug]; ok {
		slug = s
	}
	if coats[slug] {
		return "", slug
	}
	return slug, ""
}
