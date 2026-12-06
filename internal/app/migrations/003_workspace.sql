CREATE TABLE messages (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    author_id bigint,
    body text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (project_id, author_id) REFERENCES project_members (project_id, student_id)
);

CREATE INDEX messages_project_idx ON messages (project_id, id DESC);

CREATE TABLE milestones (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    title text NOT NULL,
    due_date date,
    done boolean NOT NULL DEFAULT false,
    UNIQUE (project_id, id)
);

CREATE TABLE tasks (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    title text NOT NULL,
    assignee_id bigint,
    milestone_id bigint,
    due_date date,
    done boolean NOT NULL DEFAULT false,
    FOREIGN KEY (project_id, assignee_id) REFERENCES project_members (project_id, student_id),
    FOREIGN KEY (project_id, milestone_id) REFERENCES milestones (project_id, id)
);

CREATE INDEX tasks_project_idx ON tasks (project_id, id);

CREATE TABLE project_links (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    title text NOT NULL,
    url text NOT NULL,
    UNIQUE (project_id, url)
);
