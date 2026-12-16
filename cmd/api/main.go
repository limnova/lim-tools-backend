package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"

	"github.com/limnova/lim-tools-backend/internal/app"
	"github.com/limnova/lim-tools-backend/internal/config"
	"github.com/limnova/lim-tools-backend/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		slog.Error("API stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if os.Getenv(gin.EnvGinMode) == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	cfg, err := config.Load()
	// The zero log level is INFO, including on configuration failures.
	log := logging.New(os.Stdout, cfg.LogLevel)
	slog.SetDefault(log)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return app.Run(ctx, cfg, log)
}
