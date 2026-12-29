-- 008_dev_refactor_data_instance_transitioning.sql

ALTER TABLE data_instances
    ADD COLUMN IF NOT EXISTS source_data_instance_id VARCHAR(255) REFERENCES data_instances(id),
    ADD COLUMN IF NOT EXISTS transitioned BOOLEAN NOT NULL DEFAULT TRUE;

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
