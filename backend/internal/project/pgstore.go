package project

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

const columns = `id, name, repo_url, branch, container_port, created_at, updated_at`

func scan(row pgx.Row) (Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.Name, &p.RepoURL, &p.Branch, &p.ContainerPort, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return p, mapErr(err)
}

// mapErr turns a unique violation into ErrConflict.
func mapErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}

func (s *PGStore) List(ctx context.Context) ([]Project, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM projects ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) Get(ctx context.Context, id int64) (Project, error) {
	return scan(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM projects WHERE id = $1`, id))
}

func (s *PGStore) Create(ctx context.Context, in Input) (Project, error) {
	return scan(s.pool.QueryRow(ctx,
		`INSERT INTO projects (name, repo_url, branch, container_port)
		 VALUES ($1, $2, $3, $4) RETURNING `+columns,
		in.Name, in.RepoURL, in.Branch, in.ContainerPort))
}

func (s *PGStore) Update(ctx context.Context, id int64, in Input) (Project, error) {
	return scan(s.pool.QueryRow(ctx,
		`UPDATE projects SET name = $2, repo_url = $3, branch = $4, container_port = $5, updated_at = now()
		 WHERE id = $1 RETURNING `+columns,
		id, in.Name, in.RepoURL, in.Branch, in.ContainerPort))
}

func (s *PGStore) Delete(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
