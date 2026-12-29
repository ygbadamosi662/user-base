package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"user-base/internal/storage/dbs"
)

// TxManager implements repositories.TxManager using a pgxpool.Pool.
type TxManager struct {
	pool *pgxpool.Pool
}

// NewTxManager creates a PostgreSQL transaction manager.
func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
}

// RunInTx executes fn inside a PostgreSQL transaction, propagating compound rollback errors if any.
func (m *TxManager) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if existing, ok := ctx.Value(dbs.TxKey{}).(pgx.Tx); ok && existing != nil {
		return fn(ctx)
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin postgres transaction: %w", err)
	}

	txCtx := context.WithValue(ctx, dbs.TxKey{}, tx)
	if err := fn(txCtx); err != nil {
		rbErr := tx.Rollback(ctx)
		if rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			return fmt.Errorf("transaction failed (%w); rollback failed (%v)", err, rbErr)
		}
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit postgres transaction: %w", err)
	}
	return nil
}
