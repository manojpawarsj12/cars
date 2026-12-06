// Package catalog reads and builds the cat image list (cats.json) and validates submitted images.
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

// Parse reads cats.json.
func Parse(data []byte) ([]Cat, error) {
	var cats []Cat
	if err := json.Unmarshal(data, &cats); err != nil {
		return nil, fmt.Errorf("cats.json: %w", err)
	}
	return cats, nil
}

const maxBytes = 5 * 1024 * 1024

var types = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp"}

// The first bytes each type must start with, so a renamed non-image is rejected.
var magic = map[string]func([]byte) bool{
	"image/jpeg": func(b []byte) bool { return bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) },
	"image/png":  func(b []byte) bool { return bytes.HasPrefix(b, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) },
	"image/gif":  func(b []byte) bool { return bytes.HasPrefix(b, []byte("GIF8")) },
	"image/webp": func(b []byte) bool { return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" },
}

// Cat is one image in cats.json. Its ID is its 1-based position in the list.
type Cat struct {
	ID   int    `json:"id"`
	File string `json:"file"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

var digits = regexp.MustCompile(`\d+`)

// Num is the first number in a file name, or 0.
func Num(name string) int {
	n, err := strconv.Atoi(digits.FindString(name))
	if err != nil {
		return 0
	}
	return n
}

func typeOf(name string) string { return types[strings.ToLower(filepath.Ext(name))] }

// Manifest lists the images in dir as cats.json does. IDs are 1..N in file-name order, so they stay stable while files are only added at the end.
func Manifest(dir string) ([]Cat, error) {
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
		cats[i] = Cat{ID: i + 1, File: f.Name(), Type: typeOf(f.Name()), Size: info.Size()}
	}
	return cats, nil
}

// Check returns the problems with the submitted files in dir; empty means every file is a valid image.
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
