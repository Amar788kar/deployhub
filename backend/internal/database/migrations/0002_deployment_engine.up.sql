ALTER TABLE deployments
    ADD COLUMN rollback_of    bigint REFERENCES deployments (id) ON DELETE SET NULL,
    ADD COLUMN container_id   text,
    ADD COLUMN container_name text,
    ADD COLUMN host_port      integer,
    ADD COLUMN url            text,
    ADD COLUMN error          text,
    ADD COLUMN started_at     timestamptz;

-- One active (queued or building) deployment per project.
CREATE UNIQUE INDEX deployments_one_active_per_project
    ON deployments (project_id) WHERE status IN ('queued', 'building');

-- At most one running deployment per project.
CREATE UNIQUE INDEX deployments_one_running_per_project
    ON deployments (project_id) WHERE status = 'running';

CREATE INDEX deployments_status_idx ON deployments (status, id);
