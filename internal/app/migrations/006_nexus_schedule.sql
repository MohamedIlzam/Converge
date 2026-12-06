CREATE TABLE nexus_daily_checkins (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    local_date date NOT NULL,
    PRIMARY KEY (project_id, local_date)
);
