package deployment

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore is the PostgreSQL implementation of Store.
type PGStore struct{ pool *pgxpool.Pool }

// NewPGStore returns a Store backed by pool.
func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

const depColumns = `id, project_id, commit_sha, image_tag, status, rollback_of, container_id,
	container_name, host_port, url, error, created_at, started_at, finished_at`

func scanDep(row pgx.Row) (Deployment, error) {
	var d Deployment
	err := row.Scan(&d.ID, &d.ProjectID, &d.CommitSHA, &d.ImageTag, &d.Status, &d.RollbackOf, &d.ContainerID,
		&d.ContainerName, &d.HostPort, &d.URL, &d.Error, &d.CreatedAt, &d.StartedAt, &d.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deployment{}, ErrNotFound
	}
	return d, err
}

func collect(rows pgx.Rows, err error) ([]Deployment, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deployment{}
	for rows.Next() {
		d, err := scanDep(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

func (s *PGStore) Create(ctx context.Context, d Deployment) (Deployment, error) {
	out, err := scanDep(s.pool.QueryRow(ctx,
		`INSERT INTO deployments (project_id, status, rollback_of, image_tag, commit_sha)
		 VALUES ($1, 'queued', $2, $3, $4) RETURNING `+depColumns,
		d.ProjectID, d.RollbackOf, d.ImageTag, d.CommitSHA))
	if isUniqueViolation(err, "deployments_one_active_per_project") {
		return Deployment{}, ErrActiveDeployment
	}
	return out, err
}

func (s *PGStore) Get(ctx context.Context, id int64) (Deployment, error) {
	return scanDep(s.pool.QueryRow(ctx, `SELECT `+depColumns+` FROM deployments WHERE id = $1`, id))
}

func (s *PGStore) ListByProject(ctx context.Context, projectID int64, limit int) ([]Deployment, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+depColumns+` FROM deployments WHERE project_id = $1 ORDER BY id DESC LIMIT $2`, projectID, limit)
	return collect(rows, err)
}

func (s *PGStore) ListByStatus(ctx context.Context, statuses ...Status) ([]Deployment, error) {
	names := make([]string, len(statuses))
	for i, st := range statuses {
		names[i] = string(st)
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+depColumns+` FROM deployments WHERE status::text = ANY($1) ORDER BY id`, names)
	return collect(rows, err)
}

func (s *PGStore) ClaimNext(ctx context.Context) (Deployment, bool, error) {
	d, err := scanDep(s.pool.QueryRow(ctx,
		`UPDATE deployments SET status = 'building', started_at = now()
		 WHERE id = (SELECT id FROM deployments WHERE status = 'queued'
		             ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1)
		 RETURNING `+depColumns))
	if errors.Is(err, ErrNotFound) {
		return Deployment{}, false, nil
	}
	return d, err == nil, err
}

const updateSQL = `UPDATE deployments SET status = $3, commit_sha = $4, image_tag = $5,
	container_id = $6, container_name = $7, host_port = $8, url = $9, error = $10, finished_at = $11
	WHERE id = $1 AND status = $2`

func (s *PGStore) Update(ctx context.Context, d Deployment, from Status) error {
	if d.Status != from && !CanTransition(from, d.Status) {
		return ErrInvalidTransition
	}
	tag, err := s.pool.Exec(ctx, updateSQL, d.ID, from, d.Status, d.CommitSHA, d.ImageTag,
		d.ContainerID, d.ContainerName, d.HostPort, d.URL, d.Error, d.FinishedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrInvalidTransition
	}
	return nil
}

func (s *PGStore) Promote(ctx context.Context, next Deployment, prev *Deployment) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if prev != nil {
			tag, err := tx.Exec(ctx,
				`UPDATE deployments SET status = 'stopped' WHERE id = $1 AND status = 'running'`, prev.ID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrInvalidTransition
			}
		}
		tag, err := tx.Exec(ctx, updateSQL, next.ID, StatusBuilding, StatusRunning, next.CommitSHA, next.ImageTag,
			next.ContainerID, next.ContainerName, next.HostPort, next.URL, next.Error, next.FinishedAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrInvalidTransition
		}
		return nil
	})
}

func (s *PGStore) Running(ctx context.Context, projectID int64) (*Deployment, error) {
	d, err := scanDep(s.pool.QueryRow(ctx,
		`SELECT `+depColumns+` FROM deployments WHERE project_id = $1 AND status = 'running'`, projectID))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *PGStore) AppendLog(ctx context.Context, l Log) (Log, error) {
	err := s.pool.QueryRow(ctx,
		`INSERT INTO deployment_logs (deployment_id, stream, line) VALUES ($1, $2, $3) RETURNING id, created_at`,
		l.DeploymentID, l.Stream, l.Line).Scan(&l.ID, &l.CreatedAt)
	return l, err
}

func (s *PGStore) ListLogs(ctx context.Context, deploymentID, afterID int64, limit int) ([]Log, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, deployment_id, stream, line, created_at FROM deployment_logs
		 WHERE deployment_id = $1 AND id > $2 ORDER BY id LIMIT $3`, deploymentID, afterID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Log, error) {
		var l Log
		err := r.Scan(&l.ID, &l.DeploymentID, &l.Stream, &l.Line, &l.CreatedAt)
		return l, err
	})
}
