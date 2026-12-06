CREATE TABLE students (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    name text NOT NULL,
    university text NOT NULL,
    skills text[] NOT NULL DEFAULT '{}'
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    student_id bigint NOT NULL REFERENCES students ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);
