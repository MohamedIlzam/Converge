package app

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	Origin             string
	SecureCookie       bool
	ProjectLimit       int
	VerificationMailer VerificationMailer
}

type server struct {
	db     *pgxpool.Pool
	config Config
}

type failure struct {
	status int
	detail string
}

func (e failure) Error() string { return e.detail }

type endpoint func(http.ResponseWriter, *http.Request) error

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Debug("write response", "error", err)
	}
}

func handle(fn endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		err := fn(w, r)
		if err == nil {
			return
		}
		var f failure
		if !errors.As(err, &f) {
			slog.Error("request failed", "method", r.Method, "route", chi.RouteContext(r.Context()).RoutePattern(), "error", err)
			f = failure{500, "Something went wrong. Please try again."}
		}
		respond(w, f.status, map[string]string{"error": f.detail})
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, data any) error {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		return failure{415, "Send the request as application/json."}
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(data); err != nil {
		return failure{400, "Invalid request body."}
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return failure{400, "Send a single JSON object."}
	}
	return nil
}

func urlID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id < 1 {
		return 0, failure{404, "Resource not found."}
	}
	return id, nil
}

func New(db *pgxpool.Pool, config Config) http.Handler {
	s := &server{db: db, config: config}
	r := chi.NewRouter()
	r.Use(s.checkOrigin)
	r.Route("/api", func(r chi.Router) {
		r.Get("/health", handle(s.health))
		r.Post("/auth/register", handle(s.register))
		r.Post("/auth/login", handle(s.login))
		r.Post("/auth/logout", handle(s.logout))
		r.Post("/auth/email/request", handle(s.requestVerification))
		r.Post("/auth/email/verify", handle(s.verifyEmail))
		r.Get("/me", handle(s.me))
		r.Put("/me", handle(s.editProfile))
		r.Route("/projects", s.projectRoutes)
	})
	return r
}

func (s *server) checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if origin := r.Header.Get("Origin"); origin != "" && origin != s.config.Origin {
				respond(w, 403, map[string]string{"error": "Request origin is not allowed."})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) health(w http.ResponseWriter, r *http.Request) error {
	if err := s.db.Ping(r.Context()); err != nil {
		return failure{503, "Database unavailable."}
	}
	respond(w, 200, map[string]string{"status": "ok"})
	return nil
}
