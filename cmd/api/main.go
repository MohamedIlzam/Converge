package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/MohamedIlzam/Converge/internal/app"
	"github.com/jackc/pgx/v5/pgxpool"
)

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func run() error {
	limit, err := strconv.Atoi(env("ACTIVE_PROJECT_LIMIT", "3"))
	if err != nil || limit < 1 || limit > 50 {
		return fmt.Errorf("ACTIVE_PROJECT_LIMIT must be between 1 and 50")
	}
	secure, err := strconv.ParseBool(env("SECURE_COOKIES", "true"))
	if err != nil {
		return fmt.Errorf("SECURE_COOKIES must be true or false")
	}
	origin := env("APP_ORIGIN", "http://localhost:3000")
	parsedOrigin, err := url.Parse(origin)
	if err != nil || parsedOrigin.Hostname() == "" || (parsedOrigin.Scheme != "http" && parsedOrigin.Scheme != "https") ||
		origin != parsedOrigin.Scheme+"://"+parsedOrigin.Host || (secure && parsedOrigin.Scheme != "https") {
		return fmt.Errorf("APP_ORIGIN must be an HTTP origin with no path, using HTTPS when SECURE_COOKIES is enabled")
	}
	mailer, err := smtpMailer(secure)
	if err != nil {
		return err
	}
	conn := os.Getenv("DATABASE_URL")
	if conn == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(startup, conn)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := app.Migrate(startup, db); err != nil {
		return err
	}
	api := &http.Server{
		Addr: env("API_ADDR", "127.0.0.1:8080"),
		Handler: app.New(db, app.Config{
			Origin:             origin,
			SecureCookie:       secure,
			ProjectLimit:       limit,
			VerificationMailer: mailer,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := api.Shutdown(shutdown); err != nil {
			slog.Error("graceful shutdown", "error", err)
		}
	}()
	slog.Info("Converge API listening", "address", api.Addr)
	if err := api.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		slog.Error("Converge API stopped", "error", err)
		os.Exit(1)
	}
}
