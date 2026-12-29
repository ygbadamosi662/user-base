-- 006_dev_refactor_payload_versioning.sql

ALTER TABLE payloads
    ADD COLUMN IF NOT EXISTS versioned BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS version INT,
    ADD COLUMN IF NOT EXISTS source_payload_id VARCHAR(255) REFERENCES payloads(id),
    ADD COLUMN IF NOT EXISTS frozen_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS uq_payloads_dm_version
    ON payloads (data_model_id, version)
    WHERE version IS NOT NULL;

ALTER TABLE payload_fields
    ADD COLUMN IF NOT EXISTS stable_id VARCHAR(255) NOT NULL DEFAULT '';

UPDATE payload_fields SET stable_id = id WHERE stable_id = '';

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
