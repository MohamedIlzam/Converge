ALTER TABLE students ADD COLUMN email_verified_at timestamptz;

CREATE TABLE email_verification_tokens (
    token_hash bytea PRIMARY KEY,
    student_id bigint NOT NULL REFERENCES students ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

CREATE INDEX email_verification_student_idx ON email_verification_tokens (student_id, created_at);
CREATE INDEX email_verification_created_idx ON email_verification_tokens (created_at);
