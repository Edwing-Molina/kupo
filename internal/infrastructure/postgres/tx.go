// Package postgres implementa TxManager y repositorios SQL parametrizados sobre pgx/v5 (ADR 0002).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultPoolMaxConns          int32 = 10
	defaultPoolMinConns          int32 = 0
	defaultPoolMaxConnIdleTime         = 5 * time.Minute
	defaultPoolMaxConnLifetime         = 30 * time.Minute
	defaultPoolHealthCheckPeriod       = 1 * time.Minute
	defaultInitialPingTimeout          = 10 * time.Second
)

type txCtxKey struct{}

// DBTX unifica *pgxpool.Pool y pgx.Tx para ejecutar consultas dentro o fuera de una transacción.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// NewPoolConfig construye una configuración pgxpool segura para entornos serverless (Neon + Cloud Run).
func NewPoolConfig(databaseURL string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = defaultPoolMaxConns
	cfg.MinConns = defaultPoolMinConns
	cfg.MaxConnIdleTime = defaultPoolMaxConnIdleTime
	cfg.MaxConnLifetime = defaultPoolMaxConnLifetime
	cfg.HealthCheckPeriod = defaultPoolHealthCheckPeriod
	// Modo compatible con Neon PgBouncer (transaction pooling) evitando colisiones de prepared statements.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	return cfg, nil
}

// NewPool crea y verifica un pool de conexiones PostgreSQL con pgx/v5 y límites serverless para Neon.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := NewPoolConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, defaultInitialPingTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return pool, nil
}

// TxManager implementa application.TxManager usando transacciones PostgreSQL en context.Context.
type TxManager struct {
	pool *pgxpool.Pool
}

// NewTxManager construye un gestor de transacciones sobre el pool de pgx.
func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
}

// WithinTx ejecuta fn dentro de una transacción READ COMMITTED con rollback automático ante error.
func (m *TxManager) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txCtxKey{}).(pgx.Tx); ok {
		return fn(ctx)
	}

	tx, err := m.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	txCtx := context.WithValue(ctx, txCtxKey{}, tx)
	if err := fn(txCtx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func querier(ctx context.Context, pool *pgxpool.Pool) DBTX {
	if tx, ok := ctx.Value(txCtxKey{}).(pgx.Tx); ok {
		return tx
	}
	return pool
}

func isUniqueViolation(err error, constraintName string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return constraintName == "" || pgErr.ConstraintName == constraintName
}
