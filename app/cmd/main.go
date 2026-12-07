// Command portal runs the workshop's document portal.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"app/internal/portal"
	"app/internal/storage"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	bucket := env("BUCKET_NAME", "gdg-semarang-lab-files")
	port := env("PORT", "8080")

	store, err := storage.NewGCSStore(ctx, bucket)
	if err != nil {
		log.Fatalf("storage client: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close storage client: %v", err)
		}
	}()

	app, err := portal.New(store, portal.Config{
		BucketName:          bucket,
		ServiceAccountEmail: os.Getenv("SERVICE_ACCOUNT_EMAIL"),
	})
	if err != nil {
		log.Fatalf("portal setup: %v", err)
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("portal listening on :%s (bucket %s)", port, bucket)
		err := server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	select {
	case err := <-serverErr:
		if err != nil {
			log.Fatalf("server: %v", err)
		}
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
