package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"user-base/internal/storage"
	"user-base/internal/storage/dbs"
)

// DriverTxManager implements TxManager switching on storage.Driver.Active.
type DriverTxManager struct {
	driver *storage.Driver
}

// NewTxManager creates a DriverTxManager for the active storage driver.
func NewTxManager(driver *storage.Driver) (*DriverTxManager, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &DriverTxManager{driver: driver}, nil
}

// RunInTx executes fn atomically within a transaction for the active driver.
func (m *DriverTxManager) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	switch m.driver.Active {
	case storage.DriverPostgres:
		return m.runInPostgresTx(ctx, fn)
	default:
		return storage.NewUnsupportedDriverError(m.driver.Active, "RunInTx")
	}
}

func (m *DriverTxManager) runInPostgresTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if m.driver.Postgres == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	if existing, ok := ctx.Value(dbs.TxKey{}).(pgx.Tx); ok && existing != nil {
		return fn(ctx)
	}

	tx, err := m.driver.Postgres.Begin(ctx)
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
