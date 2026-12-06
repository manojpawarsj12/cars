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
				data, contentType, err := resizeFile(j.path, j.width, j.height)
				j.out <- result{data, contentType, err}
			}
		}()
	}
	return p
}

// Resize scales the image at path; a 0 width or height keeps the aspect ratio.
func (p *Pool) Resize(ctx context.Context, path string, width, height int) ([]byte, string, error) {
	j := job{path: path, width: width, height: height, out: make(chan result, 1)} // buffered so workers never block on abandoned jobs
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

func resizeFile(path string, width, height int) ([]byte, string, error) {
	img, err := imaging.Open(path, imaging.AutoOrientation(true))
	if err != nil {
		return nil, "", err
	}
	img = imaging.Resize(img, width, height, imaging.Lanczos)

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
