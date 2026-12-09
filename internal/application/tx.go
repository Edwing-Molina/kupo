package application

import (
	"context"
	"errors"
)

var (
	// ErrIdempotencyConflict indica que una Idempotency-Key ya fue usada con parámetros distintos.
	ErrIdempotencyConflict = errors.New("idempotency key reused with different payload")
	// ErrMissingIdempotencyKey indica que la operación requiere una Idempotency-Key no vacía.
	ErrMissingIdempotencyKey = errors.New("idempotency key is required")
)

// TxManager abstrae la ejecución atómica de transacciones sin acoplar casos de uso a PostgreSQL.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
