package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kostya19-dev/room-booking/internal/auth"
	"github.com/kostya19-dev/room-booking/internal/booking"
	"github.com/kostya19-dev/room-booking/internal/config"
	"github.com/kostya19-dev/room-booking/internal/httpapi"
	"github.com/kostya19-dev/room-booking/internal/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("application stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	if len(os.Args) > 2 || (command != "serve" && command != "migrate" && command != "admin") {
		return errors.New("usage: api [serve|migrate|admin]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return errors.New("invalid DATABASE_URL")
	}
	poolConfig.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(startup, poolConfig)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = pool.Ping(startup); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	store := postgres.New(pool)
	if err = store.Migrate(startup, cfg.MigrationsDir); err != nil {
		return err
	}
	if command == "migrate" {
		logger.Info("migrations applied")
		return nil
	}
	tokens, err := auth.NewTokens(cfg.JWTSecret, cfg.TokenTTL)
	if err != nil {
		return err
	}
	users, err := auth.New(store, tokens)
	if err != nil {
		return err
	}
	if command == "admin" {
		admin, err := users.CreateAdmin(startup, os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"))
		if err != nil {
			return fmt.Errorf("create administrator: %w", err)
		}
		logger.Info("administrator created", "id", admin.ID)
		return nil
	}

	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           httpapi.New(users, booking.New(store, cfg.Horizon), pool.Ping, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("server started", "address", cfg.Address)
		serverErrors <- server.ListenAndServe()
	}()
	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
			return err
		}
		logger.Info("server stopped")
		return nil
	}
}
