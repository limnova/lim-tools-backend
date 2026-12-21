package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/limnova/lim-tools-backend/internal/config"
	"github.com/limnova/lim-tools-backend/internal/modules/projects/postgres"
	"github.com/limnova/lim-tools-backend/internal/platform/database"
	"github.com/limnova/lim-tools-backend/internal/platform/identity"
	"github.com/limnova/lim-tools-backend/migrations"
)

func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	verify, err := identity.NewClerk(cfg.ClerkIssuer, cfg.AppOrigin, cfg.OwnerID, cfg.ClerkJWTKey)
	if err != nil {
		return err
	}
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	db, err := database.Open(startup, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := migrations.Check(startup, db); err != nil {
		return err
	}
	cancel()

	srv := &http.Server{
		Handler:           NewHandler(postgres.New(db), db.PingContext, log, verify),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	log.Info("API listening", "addr", listener.Addr().String())
	return serve(ctx, srv, listener)
}

func serve(ctx context.Context, srv *http.Server, listener net.Listener) error {
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
