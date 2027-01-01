package webhook

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PGDeliveries stores delivery ids in webhook_deliveries.
type PGDeliveries struct{ pool *pgxpool.Pool }

// NewPGDeliveries returns a Deliveries backed by pool.
func NewPGDeliveries(pool *pgxpool.Pool) *PGDeliveries { return &PGDeliveries{pool: pool} }

// Claim inserts id atomically: of two concurrent deliveries with the same
// id, only one gets true. Ids older than 30 days are pruned on the way.
func (s *PGDeliveries) Claim(ctx context.Context, id, event string) (bool, error) {
	if _, err := s.pool.Exec(ctx,
		`DELETE FROM webhook_deliveries WHERE received_at < now() - interval '30 days'`); err != nil {
		return false, err
	}
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO webhook_deliveries (delivery_id, event) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, event)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// Release deletes id.
func (s *PGDeliveries) Release(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM webhook_deliveries WHERE delivery_id = $1`, id)
	return err
}
