// Image dataset tools: check [dir], add [dir], add-breeds dir, manifest. The dataset folder is CATS_DIR (default assets).
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"catmemes/internal/catalog"
)

// writeManifest rebuilds cats.json from catsDir, keeping each file's category and breed
// from the current cats.json; labels adds or overrides them.
func writeManifest(catsDir string, labels map[string]catalog.Cat) error {
	keep := map[string]catalog.Cat{}
	if data, err := os.ReadFile("cats.json"); err == nil {
		old, err := catalog.Parse(data)
		if err != nil {
			return err
		}
		for _, c := range old {
			keep[c.File] = c
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for f, l := range labels {
		keep[f] = l
	}
	cats, err := catalog.Manifest(catsDir, keep)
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
		return writeManifest(catsDir, nil)
	case "relabel":
		labels, err := relabel()
		if err != nil {
			return err
		}
		return writeManifest(catsDir, labels)
	case "add-breeds":
		if len(args) < 2 {
			return errUsage
		}
		return addBreeds(args[1], catsDir)
	case "check", "add":
		problems, err := catalog.Check(dir)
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
				files = append(files, e.Name())
			}
		}
		fmt.Printf("%d submission(s) OK\n", len(files))
		if args[0] == "check" || len(files) == 0 {
			return nil
		}
		next, err := nextNum(catsDir)
		if err != nil {
			return err
		}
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
		return writeManifest(catsDir, nil)
	}
	return errUsage
}

var errUsage = fmt.Errorf("usage: go run ./cmd/cats manifest | check [dir] | add [dir] | add-breeds dir\n" +
	"add-breeds copies dir/<breed>/* in as photos of that breed (or coat), e.g. dir/maine_coon_cat/001.png; images already in the dataset are skipped\n" +
	"relabel applies the breed mapping in internal/catalog to cats.json")

func nextNum(catsDir string) (int, error) {
	existing, err := os.ReadDir(catsDir)
	if err != nil {
		return 0, err
	}
	next := 0
	for _, e := range existing {
		next = max(next, catalog.Num(e.Name()))
	}
	return next + 1, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// addBreeds copies each dir/<breed>/ image into catsDir as a photo of that breed, skipping exact duplicates.
// The source folder is left as it was.
func addBreeds(dir, catsDir string) error {
	breedDirs, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	// Check everything before copying anything.
	type item struct{ src, breed string }
	var items []item
	for _, d := range breedDirs {
		if !d.IsDir() {
			continue
		}
		breed := catalog.Slug(d.Name())
		if breed == "" {
			return fmt.Errorf("%s: can't make a breed name of letters a-z from this folder name", d.Name())
		}
		sub := filepath.Join(dir, d.Name())
		problems, err := catalog.Check(sub)
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			return fmt.Errorf("%s:\n%s", d.Name(), strings.Join(problems, "\n"))
		}
		files, err := os.ReadDir(sub)
		if err != nil {
			return err
		}
		for _, f := range files {
			if f.Name() != ".gitkeep" {
				items = append(items, item{filepath.Join(sub, f.Name()), breed})
			}
		}
	}
	slices.SortFunc(items, func(a, b item) int { return strings.Compare(a.src, b.src) })

	seen := map[string]bool{}
	existing, err := os.ReadDir(catsDir)
	if err != nil {
		return err
	}
	for _, e := range existing {
		h, err := hashFile(filepath.Join(catsDir, e.Name()))
		if err != nil {
			return err
		}
		seen[h] = true
	}
	next, err := nextNum(catsDir)
	if err != nil {
		return err
	}
	labels := map[string]catalog.Cat{}
	skipped := 0
	for _, it := range items {
		h, err := hashFile(it.src)
		if err != nil {
			return err
		}
		if seen[h] {
			skipped++
			continue
		}
		seen[h] = true
		ext := strings.ToLower(filepath.Ext(it.src))
		if ext == ".jpeg" {
			ext = ".jpg"
		}
		to := strconv.Itoa(next) + ext
		if err := copyFile(it.src, filepath.Join(catsDir, to)); err != nil {
			return err
		}
		breed, coat := catalog.Label(it.breed)
		labels[to] = catalog.Cat{Category: "photos", Breed: breed, Coat: coat}
		next++
	}
	fmt.Printf("added %d photos, skipped %d duplicates\n", len(labels), skipped)
	return writeManifest(catsDir, labels)
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // never overwrite a cat
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func main() {
	catsDir := os.Getenv("CATS_DIR")
	if catsDir == "" {
		catsDir = "assets"
	}
	if err := run(os.Args[1:], catsDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if err == errUsage {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

// relabel runs every breed or coat in cats.json through catalog.Label again, after the mapping changes.
func relabel() (map[string]catalog.Cat, error) {
	data, err := os.ReadFile("cats.json")
	if err != nil {
		return nil, err
	}
	cats, err := catalog.Parse(data)
	if err != nil {
		return nil, err
	}
	labels := map[string]catalog.Cat{}
	for _, c := range cats {
		if l := c.Breed + c.Coat; l != "" {
			c.Breed, c.Coat = catalog.Label(l)
			labels[c.File] = c
		}
	}
	return labels, nil
}
