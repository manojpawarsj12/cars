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
	cats, _ := Manifest(dir, map[string]Cat{"2.png": {Category: "photos", Breed: "persian"}})
	var files []string
	for _, c := range cats {
		files = append(files, c.File)
	}
	if !slices.Equal(files, []string{"fake.gif", "2.png", "10.jpg"}) || cats[2].ID != 3 {
		t.Fatalf("manifest order: %v", files)
	}
	if cats[1].Category != "photos" || cats[1].Breed != "persian" || cats[2].Category != "submitted" || cats[2].Breed != "" {
		t.Fatalf("manifest labels: %+v", cats)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"maine_coon_cat": "maine-coon", "Tabby Cat": "tabby", "Mixed Breed": "mixed-breed", "Persian": "persian", "cat": "cat", "b4d!": ""} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLabel(t *testing.T) {
	for in, want := range map[string][2]string{
		"maine-coon": {"maine-coon", ""}, "canadian-hairless": {"sphynx", ""}, "oriental-tabby": {"oriental-shorthair", ""},
		"calico": {"", "calico"}, "tiger": {"", "tabby"}, "tabby": {"", "tabby"},
	} {
		if b, c := Label(in); b != want[0] || c != want[1] {
			t.Errorf("Label(%q) = %q, %q; want %q, %q", in, b, c, want[0], want[1])
		}
	}
}
