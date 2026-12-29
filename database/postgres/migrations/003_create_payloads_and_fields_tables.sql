-- 003_create_payloads_and_fields_tables.sql

CREATE TABLE IF NOT EXISTS payloads (
    id VARCHAR(255) PRIMARY KEY,
    data_model_id VARCHAR(255) NOT NULL REFERENCES data_models(id),
    name VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    versioned BOOLEAN NOT NULL DEFAULT FALSE,
    version INT,
    source_payload_id VARCHAR(255) REFERENCES payloads(id),
    frozen_at TIMESTAMPTZ,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_payloads_dm_version
    ON payloads (data_model_id, version)
    WHERE version IS NOT NULL;

CREATE TABLE IF NOT EXISTS payload_fields (
    id VARCHAR(255) PRIMARY KEY,
    stable_id VARCHAR(255) NOT NULL DEFAULT '',
    payload_id VARCHAR(255) NOT NULL REFERENCES payloads(id),
    name VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    field_type VARCHAR(50) NOT NULL,
    required BOOLEAN NOT NULL DEFAULT FALSE,
    is_unique BOOLEAN NOT NULL DEFAULT FALSE,
    can_be_edited_after_creation BOOLEAN NOT NULL DEFAULT TRUE,
    default_value JSONB,
    type_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    display_order INT NOT NULL DEFAULT 0,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_payload_fields_active_name
    ON payload_fields (payload_id, LOWER(TRIM(name)))
    WHERE status = 'active';

CREATE TABLE IF NOT EXISTS transition_mandates (
    id VARCHAR(255) PRIMARY KEY,
    payload_id VARCHAR(255) NOT NULL REFERENCES payloads(id) ON DELETE CASCADE,
    target_field_id VARCHAR(255) NOT NULL REFERENCES payload_fields(id),
    required BOOLEAN NOT NULL DEFAULT FALSE,
    default_value JSONB,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_transition_mandate_payload_field UNIQUE (payload_id, target_field_id)
);
