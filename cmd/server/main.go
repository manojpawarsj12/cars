// Command server runs the cat memes site on a VPS. Settings come from the environment;
// see .env.example.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"catmemes"
	"catmemes/internal/catalog"
	"catmemes/internal/server"
)

func main() {
	if err := loadEnvFile(".env"); err != nil {
		log.Fatal(err)
	}
	site, err := url.Parse(os.Getenv("SITE_URL"))
	if err != nil || (site.Scheme != "https" && site.Scheme != "http") || site.Host == "" {
		log.Fatal("SITE_URL must be the site's public address, e.g. https://cats.example.com")
	}
	siteURL := strings.TrimSuffix(site.String(), "/")
	cats, err := catalog.Parse(catmemes.CatsJSON)
	if err != nil {
		log.Fatal(err)
	}
	s := server.New(cats, siteURL, os.Getenv("IMAGE_BASE_URL"), env("STATIC_DIR", "web"), env("IMAGES_DIR", "assets"))

	srv := &http.Server{
		Addr:              env("ADDR", ":8080"),
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	log.Printf("serving %d cats on %s", len(cats), srv.Addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// loadEnvFile sets KEY=value lines from path, if it exists. Variables already set in the
// environment win, so systemd's EnvironmentFile or a shell export still override it.
func loadEnvFile(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" || strings.HasPrefix(key, "#") {
			continue
		}
		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, strings.Trim(strings.TrimSpace(value), `"'`))
		}
	}
	return nil
}
