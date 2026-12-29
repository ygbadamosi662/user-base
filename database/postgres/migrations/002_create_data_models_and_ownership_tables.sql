-- 002_create_data_models_and_ownership_tables.sql

CREATE TABLE IF NOT EXISTS data_models (
    id VARCHAR(255) PRIMARY KEY,
    owner_id VARCHAR(255) NOT NULL REFERENCES merchants(id),
    name VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    payload_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ownership_transfers (
    id VARCHAR(255) PRIMARY KEY,
    data_model_id VARCHAR(255) NOT NULL REFERENCES data_models(id),
    from_owner_id VARCHAR(255) NOT NULL REFERENCES merchants(id),
    to_owner_id VARCHAR(255) NOT NULL REFERENCES merchants(id),
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    expires_at TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_ownership_transfers_pending_dm
    ON ownership_transfers (data_model_id)
    WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS ownership_history (
    id VARCHAR(255) PRIMARY KEY,
    data_model_id VARCHAR(255) NOT NULL REFERENCES data_models(id),
    owner_id VARCHAR(255) NOT NULL REFERENCES merchants(id),
    previous_owner_id VARCHAR(255) REFERENCES merchants(id),
    transfer_id VARCHAR(255) REFERENCES ownership_transfers(id),
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS confirmation_challenges (
    id VARCHAR(255) PRIMARY KEY,
    merchant_id VARCHAR(255) NOT NULL REFERENCES merchants(id),
    data_model_id VARCHAR(255) NOT NULL REFERENCES data_models(id),
    operation VARCHAR(100) NOT NULL,
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    warning_message TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS audit_events (
    id VARCHAR(255) PRIMARY KEY,
    actor_id VARCHAR(255) NOT NULL REFERENCES merchants(id),
    entity_type VARCHAR(100) NOT NULL,
    entity_id VARCHAR(255) NOT NULL,
    action VARCHAR(100) NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
