package resize

import (
	"bytes"
	"context"
	"image"
	"path/filepath"
	"testing"

	"github.com/disintegration/imaging"
)

func TestResize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cat.jpg")
	if err := imaging.Save(imaging.New(400, 200, image.Black.C), path); err != nil {
		t.Fatal(err)
	}
	p := NewPool(2)
	cases := []struct{ w, h, wantW, wantH int }{
		{100, 0, 100, 50}, // keeps the aspect ratio
		{0, 50, 100, 50},
		{30, 30, 30, 30}, // both set: exact size
	}
	for _, c := range cases {
		data, contentType, err := p.Resize(context.Background(), path, c.w, c.h)
		if err != nil || contentType != "image/jpeg" {
			t.Fatalf("%dx%d: %v %s", c.w, c.h, err, contentType)
		}
		img, err := imaging.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds().Dx() != c.wantW || img.Bounds().Dy() != c.wantH {
			t.Errorf("%dx%d: got %v, %v", c.w, c.h, img.Bounds(), err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := NewPool(0).Resize(ctx, path, 10, 10); err == nil {
		t.Error("a cancelled request should not wait for a worker")
	}
}
