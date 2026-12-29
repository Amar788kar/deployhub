CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         text        NOT NULL,
    password_hash text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

CREATE TABLE projects (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name           text        NOT NULL,
    repo_url       text        NOT NULL,
    branch         text        NOT NULL DEFAULT 'main',
    container_port integer     NOT NULL CHECK (container_port BETWEEN 1 AND 65535),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX projects_name_key ON projects (lower(name));

CREATE TYPE deployment_status AS ENUM ('queued', 'building', 'running', 'failed', 'stopped');

CREATE TABLE deployments (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id  bigint            NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    commit_sha  text,
    image_tag   text,
    status      deployment_status NOT NULL DEFAULT 'queued',
    created_at  timestamptz       NOT NULL DEFAULT now(),
    finished_at timestamptz
);
CREATE INDEX deployments_project_created_idx ON deployments (project_id, created_at DESC);

CREATE TABLE deployment_logs (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    deployment_id bigint      NOT NULL REFERENCES deployments (id) ON DELETE CASCADE,
    stream        text        NOT NULL DEFAULT 'system',
    line          text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX deployment_logs_deployment_idx ON deployment_logs (deployment_id, id);
