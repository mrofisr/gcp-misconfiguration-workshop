// Command portal runs the HimaDocs document portal.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"app/internal/auth"
	"app/internal/config"
	"app/internal/portal"
	"app/internal/storage"
)

func main() {
	logger := portal.NewLogger(os.Stdout)

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	if cfg.Dev {
		logger.Warn("development mode: using the public dev-only session key")
	}
	if cfg.DevAccounts {
		logger.Warn("development mode: using the public dev-only accounts ayu and bima; their passwords are on the sign-in page")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := storage.NewGCSStore(ctx, cfg.BucketName)
	if err != nil {
		logger.Error("storage client", "error", err.Error())
		os.Exit(1)
	}
	defer func() {
		if err := store.Close(); err != nil {
			logger.Warn("close storage client", "error", err.Error())
		}
	}()

	app, err := portal.New(store, auth.NewSessions(cfg.SessionKey, cfg.Accounts), portal.Options{
		BucketName:  cfg.BucketName,
		Dev:         cfg.Dev,
		Accounts:    cfg.Accounts,
		DevAccounts: cfg.DevAccounts,
	}, logger)
	if err != nil {
		logger.Error("portal setup", "error", err.Error())
		os.Exit(1)
	}

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("portal listening", "port", cfg.Port, "dev", cfg.Dev)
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
			logger.Error("server", "error", err.Error())
			os.Exit(1)
		}
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Warn("shutdown", "error", err.Error())
	}
}
