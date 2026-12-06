package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const sessionLifetime = 7 * 24 * time.Hour
const sessionCookie = "converge_session"

// Used for missing accounts to perform equivalent password work during login.
var dummyHash = []byte("$2a$10$RqDXX9YmZiuuvlkxigPEsOUteOo8qhuXtY5ZfxhoNkLyddDQMdKla")

type student struct {
	ID            int64    `json:"id"`
	EmailVerified bool     `json:"emailVerified"`
	Email         string   `json:"email"`
	Name          string   `json:"name"`
	University    string   `json:"university"`
	Skills        []string `json:"skills"`
}

type profileInput struct {
	Name       string   `json:"name"`
	University string   `json:"university"`
	Skills     []string `json:"skills"`
}

func (p *profileInput) validate() error {
	p.Name = strings.TrimSpace(p.Name)
	p.University = strings.TrimSpace(p.University)
	if !validText(p.Name, 2, 80) || !validText(p.University, 2, 100) {
		return failure{400, "Enter your name and university."}
	}
	var err error
	p.Skills, err = cleanTags(p.Skills)
	return err
}

func validText(value string, min, max int) bool {
	length := utf8.RuneCountInString(value)
	return length >= min && length <= max && !strings.ContainsRune(value, 0)
}

func cleanTags(tags []string) ([]string, error) {
	if len(tags) > 8 {
		return nil, failure{400, "Add at most eight skills."}
	}
	clean := make([]string, 0, len(tags))
	seen := make(map[string]bool)
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if !validText(tag, 1, 32) {
			return nil, failure{400, "Each skill must contain 1 to 32 characters."}
		}
		key := strings.ToLower(tag)
		if !seen[key] {
			clean = append(clean, tag)
			seen[key] = true
		}
	}
	return clean, nil
}

func normalizeEmail(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	return email, err == nil && len(email) <= 254 && address.Address == email
}

func createSession(ctx context.Context, tx pgx.Tx, id int64) (string, error) {
	token := base64.RawURLEncoding.EncodeToString(randBytes())
	hash := sha256.Sum256([]byte(token))
	_, err := tx.Exec(ctx, "INSERT INTO sessions (token_hash, student_id, expires_at) VALUES ($1, $2, now() + interval '7 days')", hash[:], id)
	return token, err
}

func randBytes() []byte {
	b := make([]byte, 32)
	// Go 1.25 crypto/rand.Read fills the buffer or terminates on entropy failure.
	rand.Read(b)
	return b
}

func (s *server) cookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: s.config.SecureCookie, MaxAge: maxAge})
}

func sessionHash(r *http.Request) []byte {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || len(cookie.Value) != 43 {
		return nil
	}
	hash := sha256.Sum256([]byte(cookie.Value))
	return hash[:]
}

func (s *server) current(r *http.Request) (student, error) {
	var user student
	token := sessionHash(r)
	if token == nil {
		return user, failure{401, "Sign in to continue."}
	}
	err := s.db.QueryRow(r.Context(), `
		SELECT u.id, u.email, u.name, u.university, u.skills, u.email_verified_at IS NOT NULL
		FROM sessions s JOIN students u ON u.id=s.student_id
		WHERE s.token_hash=$1 AND s.expires_at>now()`, token).
		Scan(&user.ID, &user.Email, &user.Name, &user.University, &user.Skills, &user.EmailVerified)
	if errors.Is(err, pgx.ErrNoRows) {
		return user, failure{401, "Sign in to continue."}
	}
	return user, err
}

func (s *server) register(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		profileInput
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if err := input.profileInput.validate(); err != nil {
		return err
	}
	email, valid := normalizeEmail(input.Email)
	if !valid || len(input.Password) < 12 || len(input.Password) > 72 {
		return failure{400, "Enter a valid email and a password of 12 to 72 bytes."}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	ctx := r.Context()
	user := student{Email: email, Name: input.Name, University: input.University, Skills: input.Skills}
	var token string
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO students (email,password_hash,name,university,skills)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`, email, string(hash), user.Name, user.University, user.Skills).Scan(&user.ID)
		var duplicate *pgconn.PgError
		if errors.As(err, &duplicate) && duplicate.Code == "23505" {
			return failure{409, "An account already uses that email."}
		}
		if err != nil {
			return err
		}
		token, err = createSession(ctx, tx, user.ID)
		return err
	})
	if err != nil {
		return err
	}
	s.cookie(w, token, int(sessionLifetime.Seconds()))
	respond(w, 201, user)
	return nil
}

func (s *server) login(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	email, valid := normalizeEmail(input.Email)
	if !valid || len(input.Password) > 72 {
		return failure{401, "Email or password is incorrect."}
	}
	ctx := r.Context()
	var user student
	var hash string
	err := s.db.QueryRow(ctx, `SELECT id,email,name,university,skills,email_verified_at IS NOT NULL,password_hash FROM students WHERE email=$1`, email).
		Scan(&user.ID, &user.Email, &user.Name, &user.University, &user.Skills, &user.EmailVerified, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		hash = string(dummyHash)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password)) != nil || user.ID == 0 {
		return failure{401, "Email or password is incorrect."}
	}
	var token string
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if old := sessionHash(r); old != nil {
			if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", old); err != nil {
				return err
			}
		}
		token, err = createSession(ctx, tx, user.ID)
		return err
	})
	if err != nil {
		return err
	}
	s.cookie(w, token, int(sessionLifetime.Seconds()))
	respond(w, 200, user)
	return nil
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) error {
	if token := sessionHash(r); token != nil {
		if _, err := s.db.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash=$1", token); err != nil {
			return err
		}
	}
	s.cookie(w, "", -1)
	w.WriteHeader(204)
	return nil
}

func (s *server) me(w http.ResponseWriter, r *http.Request) error {
	user, err := s.current(r)
	if err != nil {
		return err
	}
	respond(w, 200, user)
	return nil
}

func (s *server) editProfile(w http.ResponseWriter, r *http.Request) error {
	user, err := s.current(r)
	if err != nil {
		return err
	}
	var input profileInput
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if err := input.validate(); err != nil {
		return err
	}
	if _, err := s.db.Exec(r.Context(), "UPDATE students SET name=$2, university=$3, skills=$4 WHERE id=$1",
		user.ID, input.Name, input.University, input.Skills); err != nil {
		return err
	}
	user.Name, user.University, user.Skills = input.Name, input.University, input.Skills
	respond(w, 200, user)
	return nil
}
