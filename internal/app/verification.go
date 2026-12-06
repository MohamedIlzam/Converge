package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

type VerificationMailer func(ctx context.Context, recipient, link string) error

func (s *server) verifiedStudent(r *http.Request) (student, error) {
	user, err := s.current(r)
	if err == nil && !user.EmailVerified {
		err = failure{403, "Verify your email to continue."}
	}
	return user, err
}

func (s *server) requestVerification(w http.ResponseWriter, r *http.Request) error {
	user, err := s.current(r)
	if err != nil {
		return err
	}
	if user.EmailVerified {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if s.config.VerificationMailer == nil {
		return failure{503, "Email delivery is temporarily unavailable."}
	}

	token := base64.RawURLEncoding.EncodeToString(randBytes())
	hash := sha256.Sum256([]byte(token))
	reserved := false
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// Keep issuance counts consistent across instances and concurrent resend requests.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(615019, 1)"); err != nil {
			return err
		}
		var verified bool
		if err := tx.QueryRow(ctx, "SELECT email_verified_at IS NOT NULL FROM students WHERE id=$1 FOR UPDATE", user.ID).Scan(&verified); err != nil || verified {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM email_verification_tokens WHERE created_at<now()-interval '1 hour'"); err != nil {
			return err
		}
		var accountCount, totalCount int
		var recent bool
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE student_id=$1),count(*),
			coalesce(bool_or(student_id=$1 AND created_at>=now()-interval '1 minute'),false)
			FROM email_verification_tokens WHERE created_at>=now()-interval '1 hour'`, user.ID).Scan(&accountCount, &totalCount, &recent); err != nil {
			return err
		}
		switch {
		case recent:
			w.Header().Set("Retry-After", "60")
			return failure{429, "Wait a minute before requesting another link."}
		case accountCount >= 5 || totalCount >= 120:
			w.Header().Set("Retry-After", "3600")
			return failure{429, "Too many verification emails. Try again in an hour."}
		}
		_, err := tx.Exec(ctx, `INSERT INTO email_verification_tokens (token_hash, student_id, expires_at)
			VALUES ($1,$2,now()+interval '30 minutes')`, hash[:], user.ID)
		reserved = err == nil
		return err
	})
	if err != nil {
		return err
	}
	if !reserved {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if err := s.config.VerificationMailer(ctx, user.Email, s.config.Origin+"/verify-email#"+token); err != nil {
		// The SMTP transport may have accepted the message before the connection failed.
		// Keep the link redeemable and the cooldown in place.
		return failure{503, "Email delivery could not be confirmed. Check your inbox or try again in a minute."}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *server) verifyEmail(w http.ResponseWriter, r *http.Request) error {
	user, err := s.current(r)
	if err != nil {
		return err
	}
	var input struct {
		Token string `json:"token"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	invalid := failure{400, "This verification link is invalid or expired. Request a new link from your account."}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(input.Token)
	if err != nil || len(raw) != 32 {
		return invalid
	}
	hash := sha256.Sum256([]byte(input.Token))
	err = s.db.QueryRow(r.Context(), `UPDATE students u SET email_verified_at=now()
		WHERE u.id=$1 AND u.email_verified_at IS NULL AND EXISTS (
			SELECT 1 FROM email_verification_tokens t WHERE t.student_id=u.id AND t.token_hash=$2 AND t.expires_at>now()
		) RETURNING true`, user.ID, hash[:]).Scan(&user.EmailVerified)
	if errors.Is(err, pgx.ErrNoRows) {
		return invalid
	}
	if err != nil {
		return err
	}
	respond(w, http.StatusOK, user)
	return nil
}
