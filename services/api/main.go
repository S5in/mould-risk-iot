// Command api is the REST API for the dashboard.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/S5in/mould-risk-iot/internal/alert"
	"github.com/S5in/mould-risk-iot/internal/apistore"
	"github.com/S5in/mould-risk-iot/internal/auth"
	"github.com/S5in/mould-risk-iot/internal/httpapi"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Error("DATABASE_URL is not set")
		os.Exit(1)
	}
	tokens, err := auth.NewTokens(os.Getenv("JWT_SECRET"), time.Hour)
	if err != nil {
		log.Error("JWT_SECRET problem", "err", err)
		os.Exit(1)
	}
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Error("database config invalid", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := apistore.New(pool)
	handler := httpapi.New(store, tokens, log).Handler()

	// Background job: every minute, open or close sustained-risk alerts.
	checker, err := alert.NewChecker(store, alert.DefaultConfig(), log)
	if err != nil {
		log.Error("alert config invalid", "err", err)
		os.Exit(1)
	}
	go checker.Run(ctx, time.Minute)

	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Info("api listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
