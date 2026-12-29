-- 007_dev_refactor_data_model_payload_config.sql

ALTER TABLE data_models
    ADD COLUMN IF NOT EXISTS payload_config JSONB NOT NULL DEFAULT '{}'::jsonb;
