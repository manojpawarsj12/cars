// Package resize scales images on a fixed pool of worker goroutines, so a burst of resize
// requests queues up instead of using every CPU and all memory at once.
package resize

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp" // lets imaging decode .webp files
)

// Pool runs resize jobs on a fixed number of goroutines.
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

// NewPool starts `workers` goroutines that run resize jobs until the program exits.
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

// Resize scales the image file at path. A width or height of 0 keeps the aspect ratio;
// both set gives exactly that size. It waits for a free worker, and gives up when ctx ends
// (the client went away). It returns the encoded image and its content type.
func (p *Pool) Resize(ctx context.Context, path string, width, height int) ([]byte, string, error) {
	j := job{path: path, width: width, height: height, out: make(chan result, 1)} // buffered: a worker never blocks on an abandoned job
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

	// Keep the source format; imaging can't write WebP, so those become PNG. GIFs keep only their first frame.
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
