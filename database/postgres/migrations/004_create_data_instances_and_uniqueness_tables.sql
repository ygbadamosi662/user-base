-- 004_create_data_instances_and_uniqueness_tables.sql

CREATE TABLE IF NOT EXISTS data_instances (
    id VARCHAR(255) PRIMARY KEY,
    data_model_id VARCHAR(255) NOT NULL REFERENCES data_models(id),
    payload_id VARCHAR(255) NOT NULL REFERENCES payloads(id),
    source_data_instance_id VARCHAR(255) REFERENCES data_instances(id),
    transitioned BOOLEAN NOT NULL DEFAULT TRUE,
    payload_config JSONB,
    data JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(50) NOT NULL DEFAULT 'active',
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS unique_value_reservations (
    id VARCHAR(255) PRIMARY KEY,
    data_model_id VARCHAR(255) NOT NULL REFERENCES data_models(id),
    field_id VARCHAR(255) NOT NULL,
    data_instance_id VARCHAR(255) NOT NULL REFERENCES data_instances(id),
    normalized_value TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_unique_value_per_model_field UNIQUE (data_model_id, field_id, normalized_value)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_data_instances_source_payload
    ON data_instances (source_data_instance_id, payload_id)
    WHERE source_data_instance_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS applied_mandates (
    id VARCHAR(255) PRIMARY KEY,
    data_instance_id VARCHAR(255) NOT NULL REFERENCES data_instances(id) ON DELETE CASCADE,
    transition_mandate_id VARCHAR(255) NOT NULL REFERENCES transition_mandates(id),
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_applied_mandate_instance_mandate UNIQUE (data_instance_id, transition_mandate_id)
);
