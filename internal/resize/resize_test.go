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
	cases := []struct {
		w, h         int
		crop         bool
		wantW, wantH int
	}{
		{100, 0, false, 100, 50}, // keeps the aspect ratio
		{0, 50, false, 100, 50},
		{30, 30, false, 30, 30}, // both set: exact size
		{30, 30, true, 30, 30},  // cropped to exact size
		{100, 0, true, 100, 50}, // crop needs both sizes, so it's ignored
	}
	for _, c := range cases {
		data, contentType, err := p.Resize(context.Background(), path, c.w, c.h, c.crop)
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
	if _, _, err := NewPool(0).Resize(ctx, path, 10, 10, false); err == nil {
		t.Error("a cancelled request should not wait for a worker")
	}
}

func TestCropKeepsTheMiddle(t *testing.T) {
	// Left half black, right half white: a square crop of the middle has both, a stretch keeps the halves.
	img := imaging.New(400, 200, image.White.C)
	img = imaging.Paste(img, imaging.New(200, 200, image.Black.C), image.Pt(0, 0))
	path := filepath.Join(t.TempDir(), "half.png")
	if err := imaging.Save(img, path); err != nil {
		t.Fatal(err)
	}
	data, _, err := NewPool(1).Resize(context.Background(), path, 100, 100, true)
	if err != nil {
		t.Fatal(err)
	}
	out, err := imaging.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	// The crop is the middle 200x200 of the original: black on the left, white on the right.
	if r, _, _, _ := out.At(10, 50).RGBA(); r > 0x1000 {
		t.Errorf("left edge should be black, got %v", out.At(10, 50))
	}
	if r, _, _, _ := out.At(90, 50).RGBA(); r < 0xf000 {
		t.Errorf("right edge should be white, got %v", out.At(90, 50))
	}
}
