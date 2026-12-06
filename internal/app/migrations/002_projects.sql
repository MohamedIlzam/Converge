CREATE TABLE projects (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    leader_id bigint NOT NULL REFERENCES students,
    title text NOT NULL,
    description text NOT NULL,
    category text NOT NULL CHECK (category IN ('passion', 'hackathon', 'startup')),
    visibility text NOT NULL CHECK (visibility IN ('public', 'private')),
    join_mode text NOT NULL CHECK (join_mode IN ('instant', 'approval')),
    skills text[] NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    ends_at timestamptz NOT NULL
);

CREATE INDEX projects_public_idx ON projects (id DESC) WHERE visibility = 'public';

CREATE TABLE project_members (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    student_id bigint NOT NULL REFERENCES students,
    joined_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, student_id)
);

CREATE INDEX project_members_student_idx ON project_members (student_id, project_id);

CREATE TABLE applications (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    student_id bigint NOT NULL REFERENCES students,
    note text NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined')),
    PRIMARY KEY (project_id, student_id)
);

CREATE TABLE invitations (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    student_id bigint NOT NULL REFERENCES students,
    PRIMARY KEY (project_id, student_id)
);

CREATE INDEX invitations_student_idx ON invitations (student_id);
