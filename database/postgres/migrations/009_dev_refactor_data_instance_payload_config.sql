-- 009_dev_refactor_data_instance_payload_config.sql

ALTER TABLE data_instances
    ADD COLUMN IF NOT EXISTS payload_config JSONB;
