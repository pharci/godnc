package db

import (
	"context"
	_ "embed"

	"github.com/jackc/pgx/v5/pgxpool"
)

func InitSchema(ctx context.Context, pool *pgxpool.Pool, schemaSQL string) error {
	_, err := pool.Exec(ctx, schemaSQL)
	return err
}
