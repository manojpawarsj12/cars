// Image dataset tools.
//
//	go run ./cmd/cats check [dir]   validate images waiting in submissions/
//	go run ./cmd/cats add [dir]     move them into the dataset and rebuild cats.json
//	go run ./cmd/cats manifest      rebuild cats.json from the dataset
//
// The dataset folder is CATS_DIR (default archive/cats_from_memes).
package main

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

const maxBytes = 5 * 1024 * 1024

var types = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp"}

// The first bytes each type must start with, so a renamed non-image is rejected.
var magic = map[string]func([]byte) bool{
	"image/jpeg": func(b []byte) bool { return bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}) },
	"image/png":  func(b []byte) bool { return bytes.HasPrefix(b, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) },
	"image/gif":  func(b []byte) bool { return bytes.HasPrefix(b, []byte("GIF8")) },
	"image/webp": func(b []byte) bool { return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" },
}

type cat struct {
	ID   int    `json:"id"`
	File string `json:"file"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

var digits = regexp.MustCompile(`\d+`)

func num(name string) int {
	n, err := strconv.Atoi(digits.FindString(name))
	if err != nil {
		return 0
	}
	return n
}

func typeOf(name string) string { return types[strings.ToLower(filepath.Ext(name))] }

// IDs are 1..N in file-name order, so they stay stable while files are only added at the end.
func manifest(dir string) ([]cat, error) {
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
		if d := num(a.Name()) - num(b.Name()); d != 0 {
			return d
		}
		return strings.Compare(a.Name(), b.Name())
	})
	cats := make([]cat, len(files))
	for i, f := range files {
		info, err := f.Info()
		if err != nil {
			return nil, err
		}
		cats[i] = cat{ID: i + 1, File: f.Name(), Type: typeOf(f.Name()), Size: info.Size()}
	}
	return cats, nil
}

// Returns a list of problems; empty means every file is a valid image.
func check(dir string) ([]string, error) {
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

func writeManifest(catsDir string) error {
	cats, err := manifest(catsDir)
	if err != nil {
		return err
	}
	out, err := json.MarshalIndent(cats, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile("cats.json", append(out, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote cats.json with %d cats from %s\n", len(cats), catsDir)
	return nil
}

func run(args []string, catsDir string) error {
	if len(args) == 0 {
		return errUsage
	}
	dir := "submissions"
	if len(args) > 1 {
		dir = args[1]
	}
	switch args[0] {
	case "manifest":
		return writeManifest(catsDir)
	case "check", "add":
		problems, err := check(dir)
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			return fmt.Errorf("%s", strings.Join(problems, "\n"))
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		var files []string
		for _, e := range entries {
			if e.Name() != ".gitkeep" {
				files = append(files, e.Name()) // ReadDir returns names sorted
			}
		}
		fmt.Printf("%d submission(s) OK\n", len(files))
		if args[0] == "check" || len(files) == 0 {
			return nil
		}
		existing, err := os.ReadDir(catsDir)
		if err != nil {
			return err
		}
		next := 0
		for _, e := range existing {
			next = max(next, num(e.Name()))
		}
		next++
		for _, f := range files {
			ext := strings.ToLower(filepath.Ext(f))
			if ext == ".jpeg" {
				ext = ".jpg"
			}
			to := strconv.Itoa(next) + ext
			if err := os.Rename(filepath.Join(dir, f), filepath.Join(catsDir, to)); err != nil {
				return err
			}
			fmt.Printf("%s -> %s\n", f, to)
			next++
		}
		return writeManifest(catsDir)
	}
	return errUsage
}

var errUsage = fmt.Errorf("usage: go run ./cmd/cats manifest | check [dir] | add [dir]")

func main() {
	catsDir := os.Getenv("CATS_DIR")
	if catsDir == "" {
		catsDir = "archive/cats_from_memes"
	}
	if err := run(os.Args[1:], catsDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if err == errUsage {
			os.Exit(2)
		}
		os.Exit(1)
	}
}
