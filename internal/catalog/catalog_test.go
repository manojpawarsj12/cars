package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCheckAndManifest(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "10.jpg"), []byte("\xff\xd8\xffx"), 0o644)
	os.WriteFile(filepath.Join(dir, "2.png"), []byte("\x89PNG\r\n\x1a\nx"), 0o644)
	os.WriteFile(filepath.Join(dir, "fake.gif"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)

	problems, err := Check(dir)
	if err != nil || len(problems) != 2 || !strings.Contains(problems[0], "not a real image/gif") || !strings.Contains(problems[1], "only .jpg") {
		t.Fatalf("check: %v %v", problems, err)
	}
	cats, _ := Manifest(dir)
	var files []string
	for _, c := range cats {
		files = append(files, c.File)
	}
	if !slices.Equal(files, []string{"fake.gif", "2.png", "10.jpg"}) || cats[2].ID != 3 {
		t.Fatalf("manifest order: %v", files)
	}
}
