// Package resize scales images on a fixed worker pool, so bursts queue instead of exhausting CPU and memory.
package resize

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp" // WebP decoding
)

type Pool struct {
	jobs chan job
}

type job struct {
	path          string
	width, height int
	crop          bool
	out           chan result
}

type result struct {
	data        []byte
	contentType string
	err         error
}

func NewPool(workers int) *Pool {
	p := &Pool{jobs: make(chan job)}
	for range workers {
		go func() {
			for j := range p.jobs {
				data, contentType, err := resizeFile(j.path, j.width, j.height, j.crop)
				j.out <- result{data, contentType, err}
			}
		}()
	}
	return p
}

// Resize scales the image at path; a 0 width or height keeps the aspect ratio.
// With both set, crop fills that size and trims the overflow (centred) instead of stretching.
func (p *Pool) Resize(ctx context.Context, path string, width, height int, crop bool) ([]byte, string, error) {
	j := job{path: path, width: width, height: height, crop: crop, out: make(chan result, 1)} // buffered so workers never block on abandoned jobs
	select {
	case p.jobs <- j:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	select {
	case r := <-j.out:
		return r.data, r.contentType, r.err
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
}

func resizeFile(path string, width, height int, crop bool) ([]byte, string, error) {
	img, err := imaging.Open(path, imaging.AutoOrientation(true))
	if err != nil {
		return nil, "", err
	}
	if crop && width > 0 && height > 0 {
		img = imaging.Fill(img, width, height, imaging.Center, imaging.Lanczos)
	} else {
		img = imaging.Resize(img, width, height, imaging.Lanczos)
	}

	// imaging can't write WebP, so it becomes PNG; GIFs keep the first frame.
	format, contentType := imaging.PNG, "image/png"
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		format, contentType = imaging.JPEG, "image/jpeg"
	case ".gif":
		format, contentType = imaging.GIF, "image/gif"
	}
	var buf bytes.Buffer
	if err := imaging.Encode(&buf, img, format, imaging.JPEGQuality(85)); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), contentType, nil
}
