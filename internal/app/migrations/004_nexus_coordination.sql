ALTER TABLE tasks ADD COLUMN required_skill text NOT NULL DEFAULT '';

CREATE INDEX messages_author_activity_idx ON messages (project_id, author_id, created_at DESC)
    WHERE author_id IS NOT NULL;
