package dbs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

var (
	// ErrPostgresNotInitialized is returned when GetPostgresPool is called before InitPostgresPool.
	ErrPostgresNotInitialized = errors.New("postgres connection pool is not initialized")
	// ErrNilPool is returned when attempting an operation on an invalid pool.
	ErrNilPool = errors.New("postgres connection pool reference is nil")
)

// PostgresConfig encapsulates all connection pooling and network settings for PostgreSQL.
type PostgresConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Database        string
	SSLMode         string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
	ConnTimeout     time.Duration
}

// NewPostgresConfigFromEnv loads PostgreSQL configuration from environment variables with sensible defaults.
func NewPostgresConfigFromEnv() PostgresConfig {
	_ = godotenv.Load(".env")

	host := getEnvWithFallback("PGHOST", "POSTGRES_HOST", "localhost")
	port := getEnvWithFallback("PGPORT", "POSTGRES_PORT", "5432")
	user := getEnvWithFallback("PGUSER", "POSTGRES_USER", "postgres")
	password := getEnvWithFallback("PGPASSWORD", "POSTGRES_PASSWORD", "postgres")
	database := getEnvWithFallback("PGDATABASE", "POSTGRES_DB", "user_base")
	sslMode := getEnvWithFallback("PGSSLMODE", "POSTGRES_SSLMODE", "disable")

	maxConns := int32(25)
	if val := getEnvWithFallback("PG_MAX_CONNS", "POSTGRES_MAX_CONNS", ""); val != "" {
		if parsed, err := strconv.ParseInt(val, 10, 32); err == nil && parsed > 0 {
			maxConns = int32(parsed)
		}
	}

	minConns := int32(5)
	if val := getEnvWithFallback("PG_MIN_CONNS", "POSTGRES_MIN_CONNS", ""); val != "" {
		if parsed, err := strconv.ParseInt(val, 10, 32); err == nil && parsed >= 0 {
			minConns = int32(parsed)
		}
	}

	return PostgresConfig{
		Host:            host,
		Port:            port,
		User:            user,
		Password:        password,
		Database:        database,
		SSLMode:         sslMode,
		MaxConns:        maxConns,
		MinConns:        minConns,
		MaxConnLifetime: 1 * time.Hour,
		MaxConnIdleTime: 30 * time.Minute,
		ConnTimeout:     5 * time.Second,
	}
}

// DSN returns the formatted connection string for PostgreSQL.
func (c PostgresConfig) DSN() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		c.User, c.Password, c.Host, c.Port, c.Database, c.SSLMode)
}

var (
	poolMu     sync.RWMutex
	globalPool *pgxpool.Pool
)

// InitPostgresPool initializes the standalone PostgreSQL pgxpool using the provided config.
func InitPostgresPool(ctx context.Context, cfg PostgresConfig) (*pgxpool.Pool, error) {
	poolMu.Lock()
	defer poolMu.Unlock()

	if globalPool != nil {
		globalPool.Close()
		globalPool = nil
	}

	poolCfg, err := pgxpool.ParseConfig(cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("parse postgres DSN: %w", err)
	}

	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime
	poolCfg.ConnConfig.ConnectTimeout = cfg.ConnTimeout

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create pgxpool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	globalPool = pool
	return globalPool, nil
}

// GetPostgresPool returns the active PostgreSQL connection pool.
func GetPostgresPool() (*pgxpool.Pool, error) {
	poolMu.RLock()
	defer poolMu.RUnlock()

	if globalPool == nil {
		return nil, ErrPostgresNotInitialized
	}
	return globalPool, nil
}

// ClosePostgresPool gracefully closes the global pool if initialized.
func ClosePostgresPool() {
	poolMu.Lock()
	defer poolMu.Unlock()

	if globalPool != nil {
		globalPool.Close()
		globalPool = nil
	}
}

// Querier is an abstraction satisfied by both *pgxpool.Pool and pgx.Tx.
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// TxKey is the context key used to propagate a pgx.Tx across repository calls.
type TxKey struct{}

// GetExecutor returns the active transaction from ctx if present, otherwise the pool (vec-os convention).
func GetExecutor(ctx context.Context, pool *pgxpool.Pool) (Querier, error) {
	return GetQuerier(ctx, pool)
}

// GetQuerier returns the active transaction from ctx if present, otherwise the pool.
func GetQuerier(ctx context.Context, pool *pgxpool.Pool) (Querier, error) {
	if tx, ok := ctx.Value(TxKey{}).(pgx.Tx); ok && tx != nil {
		return tx, nil
	}
	if pool == nil {
		return nil, ErrNilPool
	}
	return pool, nil
}

func getEnvWithFallback(primary, fallback, defaultVal string) string {
	if val := os.Getenv(primary); val != "" {
		return val
	}
	if val := os.Getenv(fallback); val != "" {
		return val
	}
	return defaultVal
}
