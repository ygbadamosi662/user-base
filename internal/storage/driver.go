package storage

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"user-base/internal/storage/dbs"
)

// StorageDriver identifies the active storage backend.
type StorageDriver string

const (
	DriverPostgres StorageDriver = "postgres"
)

// Driver holds the active storage backend and its initialized client.
type Driver struct {
	Active   StorageDriver
	Postgres *pgxpool.Pool
}

// GetActiveStorageDriver resolves and initializes the configured storage backend.
func GetActiveStorageDriver() (*Driver, error) {
	active := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_DRIVER")))
	if active == "" {
		active = string(DriverPostgres)
	}

	if StorageDriver(active) != DriverPostgres {
		return nil, fmt.Errorf("unsupported storage driver %q", active)
	}

	pool, err := dbs.InitPostgresPool(context.Background(), dbs.NewPostgresConfigFromEnv())
	if err != nil {
		return nil, fmt.Errorf("initialize PostgreSQL: %w", err)
	}

	return &Driver{
		Active:   DriverPostgres,
		Postgres: pool,
	}, nil
}

// Close releases resources held by the active storage backend.
func (d *Driver) Close() error {
	if d == nil {
		return nil
	}
	if d.Postgres != nil {
		d.Postgres.Close()
		d.Postgres = nil
	}
	return nil
}
