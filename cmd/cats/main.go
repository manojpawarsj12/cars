// Image dataset tools.
//
//	go run ./cmd/cats check [dir]   validate images waiting in submissions/
//	go run ./cmd/cats add [dir]     move them into the dataset and rebuild cats.json
//	go run ./cmd/cats manifest      rebuild cats.json from the dataset
//
// The dataset folder is CATS_DIR (default assets).
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"catmemes/internal/catalog"
)

func writeManifest(catsDir string) error {
	cats, err := catalog.Manifest(catsDir)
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
			next = max(next, catalog.Num(e.Name()))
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
