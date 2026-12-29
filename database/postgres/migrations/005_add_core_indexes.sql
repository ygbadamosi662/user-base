-- 005_add_core_indexes.sql

CREATE INDEX IF NOT EXISTS idx_auth_tokens_merchant ON auth_tokens (merchant_id);
CREATE INDEX IF NOT EXISTS idx_merchant_recovery_codes_merchant ON merchant_recovery_codes (merchant_id);

CREATE INDEX IF NOT EXISTS idx_data_models_owner_status ON data_models (owner_id, status);
CREATE INDEX IF NOT EXISTS idx_ownership_transfers_to_owner ON ownership_transfers (to_owner_id, status);
CREATE INDEX IF NOT EXISTS idx_ownership_history_dm ON ownership_history (data_model_id, started_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_entity ON audit_events (entity_type, entity_id, created_at);

CREATE INDEX IF NOT EXISTS idx_payloads_dm_status ON payloads (data_model_id, status);
CREATE INDEX IF NOT EXISTS idx_payload_fields_payload_order ON payload_fields (payload_id, status, display_order);

CREATE INDEX IF NOT EXISTS idx_data_instances_dm_status ON data_instances (data_model_id, status);
CREATE INDEX IF NOT EXISTS idx_data_instances_payload_status ON data_instances (payload_id, status);
CREATE INDEX IF NOT EXISTS idx_data_instances_data_gin ON data_instances USING GIN (data);
CREATE INDEX IF NOT EXISTS idx_unique_value_reservations_instance ON unique_value_reservations (data_instance_id);
CREATE INDEX IF NOT EXISTS idx_transition_mandates_payload ON transition_mandates (payload_id);
CREATE INDEX IF NOT EXISTS idx_applied_mandates_instance ON applied_mandates (data_instance_id);
