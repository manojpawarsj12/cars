// Command server runs the cat memes site on a VPS. Settings come from the environment;
// see .env.example.
package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"log/slog"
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

	"github.com/joho/godotenv"
	"gopkg.in/natefinch/lumberjack.v2"
)

func main() {
	// .env is optional; variables already in the environment (e.g. from systemd) win over it.
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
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
	// 4xx/5xx responses and resize requests go to LOG_FILE as JSON lines, rotated at 50 MB with 5 old files kept.
	// LOG_FILE may name environment variables, e.g. logs/server-$HOSTNAME.log, so each container keeps its own file.
	requestLog := &lumberjack.Logger{Filename: os.ExpandEnv(env("LOG_FILE", "logs/server.log")), MaxSize: 50, MaxBackups: 5, Compress: true}
	defer requestLog.Close()
	logger := slog.New(slog.NewJSONHandler(requestLog, nil))
	s := server.New(cats, siteURL, os.Getenv("IMAGE_BASE_URL"), env("STATIC_DIR", "web"), env("IMAGES_DIR", "assets"), logger)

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
	log.Printf("serving %d cats on %s, logging to %s", len(cats), srv.Addr, requestLog.Filename)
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
