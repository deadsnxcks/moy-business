package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"moy-business/internal/repository/postgres/sqlcgen"
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *sqlcgen.Queries
}

func New(ctx context.Context, dsn string) (*Repository, error) {
	const op = "repository.postgres.New"

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("%s: failed connection: %w", op, err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("%s: ping failed: %w", op, err)
	}

	return &Repository{
		pool:    pool,
		queries: sqlcgen.New(pool),
	}, nil
}

func (r *Repository) Close() {
	r.pool.Close()
}

func (r *Repository) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}

func (r *Repository) Pool() *pgxpool.Pool {
	return r.pool
}
