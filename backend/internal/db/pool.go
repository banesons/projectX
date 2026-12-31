package db

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"projectx/backend/internal/db/sqlc"
)

// Store wraps a pgxpool.Pool (or a pinned pgx.Tx for rolled-back tests) and sqlc.Queries.
type Store struct {
	Pool    *pgxpool.Pool
	tx      pgx.Tx
	Queries *sqlc.Queries
}

// PoolOptions configures Postgres connection pool sizing and query protocol behavior.
type PoolOptions struct {
	MaxConns       int32
	SimpleProtocol bool
}

// BuildPoolConfig parses databaseURL and applies Supabase-safe pool defaults and pooler settings.
func BuildPoolConfig(databaseURL string, opts PoolOptions) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	maxConns := opts.MaxConns
	if maxConns <= 0 {
		maxConns = 15
	}
	cfg.MaxConns = maxConns
	if cfg.MaxConns < 2 {
		cfg.MinConns = cfg.MaxConns
	} else {
		cfg.MinConns = 2
	}
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	if opts.SimpleProtocol || isPoolerPort(cfg.ConnConfig) {
		cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	}
	return cfg, nil
}

func isPoolerPort(connCfg *pgx.ConnConfig) bool {
	if connCfg == nil {
		return false
	}
	if connCfg.Port == 6543 {
		return true
	}
	for _, fb := range connCfg.Fallbacks {
		if fb != nil && fb.Port == 6543 {
			return true
		}
	}
	return false
}

// NewStore creates a pgxpool.Pool with default options and verifies connectivity with a ping.
func NewStore(ctx context.Context, databaseURL string) (*Store, error) {
	return NewStoreWithOptions(ctx, databaseURL, PoolOptions{})
}

// NewStoreWithOptions creates a pgxpool.Pool using PoolOptions and verifies connectivity with a ping.
func NewStoreWithOptions(ctx context.Context, databaseURL string, opts PoolOptions) (*Store, error) {
	cfg, err := BuildPoolConfig(databaseURL, opts)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{
		Pool:    pool,
		Queries: sqlc.New(pool),
	}, nil
}

// NewStoreFromTx wraps an existing pgx.Tx using nested savepoints for WithTx/WithTenantTx.
func NewStoreFromTx(tx pgx.Tx) *Store {
	return &Store{
		tx:      tx,
		Queries: sqlc.New(tx),
	}
}

// Close shuts down the underlying pool.
func (s *Store) Close() {
	if s != nil && s.Pool != nil {
		s.Pool.Close()
	}
}

// WithTx executes fn inside a database transaction (or savepoint if backed by a tx).
func (s *Store) WithTx(ctx context.Context, fn func(q *sqlc.Queries, tx pgx.Tx) error) error {
	var (
		tx  pgx.Tx
		err error
	)
	if s.tx != nil {
		tx, err = s.tx.Begin(ctx)
	} else {
		tx, err = s.Pool.Begin(ctx)
	}
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(s.Queries.WithTx(tx), tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// WithTenantTx executes fn inside a transaction after setting Postgres local RLS context variables.
func (s *Store) WithTenantTx(ctx context.Context, tenantID, userID uuid.UUID, fn func(q *sqlc.Queries, tx pgx.Tx) error) error {
	return s.WithTx(ctx, func(q *sqlc.Queries, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`SELECT set_config('app.current_tenant_id', $1, true), set_config('app.current_user_id', $2, true)`,
			tenantID.String(), userID.String(),
		); err != nil {
			return fmt.Errorf("set tenant rls context: %w", err)
		}
		return fn(q, tx)
	})
}
