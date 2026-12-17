package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/shyrii-delbert/brando-node/internal/auth"
	"github.com/shyrii-delbert/brando-node/internal/config"
	"github.com/shyrii-delbert/brando-node/internal/handler"
	"github.com/shyrii-delbert/brando-node/internal/media"
	"github.com/shyrii-delbert/brando-node/internal/storage"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config failed", "err", err)
		os.Exit(1)
	}

	initLogger(cfg.LogLevel)
	if cfg.Prod {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := storage.NewMySQL(cfg.MySQLDSN)
	if err != nil {
		slog.Error("connect mysql failed", "err", err)
		os.Exit(1)
	}
	if err := storage.EnsureSchema(db, cfg.Prod); err != nil {
		slog.Error("ensure schema failed", "err", err)
		os.Exit(1)
	}

	s3Store, err := storage.NewS3Store(context.Background(), cfg)
	if err != nil {
		slog.Error("init s3 store failed", "err", err)
		os.Exit(1)
	}

	router := handler.NewRouter(&handler.Server{
		Cfg:   cfg,
		DB:    db,
		S3:    s3Store,
		Media: media.NewMagickProcessor(2),
		OIDC:  auth.NewOIDCClient(nil),
	})

	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening HTTP", "addr", httpSrv.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		slog.Info("shutting down", "signal", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	case err := <-errCh:
		slog.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}

func initLogger(levelStr string) {
	level := slog.LevelInfo
	lower := strings.ToLower(levelStr)
	switch {
	case strings.Contains(lower, "debug") || strings.Contains(lower, "trace"):
		level = slog.LevelDebug
	case strings.Contains(lower, "warn"):
		level = slog.LevelWarn
	case strings.Contains(lower, "error"):
		level = slog.LevelError
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})))
}
