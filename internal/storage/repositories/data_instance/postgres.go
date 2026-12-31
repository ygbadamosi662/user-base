package data_instance

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"user-base/internal/models"
	"user-base/internal/storage/dbs"
	"user-base/internal/storage/repositories"
)

func (r *DataInstanceRepository) savePostgres(ctx context.Context, dto SaveDataInstanceDTO) (*models.DataInstance, error) {
	id := strings.TrimSpace(dto.ID)
	if id == "" {
		id = uuid.NewString()
	}
	status := dto.Status
	if status == "" {
		status = models.StatusActive
	}
	now := time.Now().UTC()
	inst := &models.DataInstance{
		ID:           id,
		DataModelID:  dto.DataModelID,
		PayloadID:    dto.PayloadID,
		Transitioned: true,
		Data:         dto.Data,
		Status:       status,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := r.createInstancePostgres(ctx, inst); err != nil {
		return nil, err
	}
	return inst, nil
}

func (r *DataInstanceRepository) findByFilterPostgres(ctx context.Context, filter DataInstanceFilter) (*repositories.PaginationDTO[*models.DataInstance], error) {
	items, err := r.listInstancesByDataModelPostgres(ctx, filter.DataModelID, filter.IncludeDeleted)
	if err != nil {
		return nil, err
	}
	return &repositories.PaginationDTO[*models.DataInstance]{
		Items: items,
		Meta:  repositories.PaginationMeta{Total: int64(len(items)), TotalPages: 1, Page: 1, Size: len(items)},
	}, nil
}

func (r *DataInstanceRepository) createInstancePostgres(ctx context.Context, inst *models.DataInstance) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("create instance querier: %w", err)
	}
	dataBytes, err := json.Marshal(inst.Data)
	if err != nil {
		return fmt.Errorf("marshal instance data: %w", err)
	}
	var cfgBytes []byte
	if inst.PayloadConfig != nil {
		cfgBytes, err = json.Marshal(inst.PayloadConfig)
		if err != nil {
			return fmt.Errorf("marshal instance payload_config: %w", err)
		}
	}
	_, err = q.Exec(ctx, `
		INSERT INTO data_instances (id, data_model_id, payload_id, source_data_instance_id, transitioned, payload_config, data, status, deleted_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, inst.ID, inst.DataModelID, inst.PayloadID, inst.SourceDataInstanceID, inst.Transitioned, cfgBytes, dataBytes, string(inst.Status), inst.DeletedAt, inst.CreatedAt, inst.UpdatedAt)
	return repositories.MapPGError("create data instance", err)
}

func (r *DataInstanceRepository) findInstanceByIDPostgres(ctx context.Context, id string) (*models.DataInstance, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("find instance querier: %w", err)
	}
	var inst models.DataInstance
	var dataBytes, cfgBytes []byte
	var status string
	err = q.QueryRow(ctx, `
		SELECT id, data_model_id, payload_id, source_data_instance_id, transitioned, payload_config, data, status, deleted_at, created_at, updated_at
		FROM data_instances WHERE id = $1
	`, id).Scan(&inst.ID, &inst.DataModelID, &inst.PayloadID, &inst.SourceDataInstanceID, &inst.Transitioned, &cfgBytes, &dataBytes, &status, &inst.DeletedAt, &inst.CreatedAt, &inst.UpdatedAt)
	if err != nil {
		return nil, repositories.MapPGError("find data instance", err)
	}
	return hydrateScannedInstance(&inst, cfgBytes, dataBytes, status)
}

func (r *DataInstanceRepository) findInstanceBySourceAndPayloadPostgres(ctx context.Context, sourceInstanceID, payloadID string) (*models.DataInstance, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("find instance by source querier: %w", err)
	}
	var inst models.DataInstance
	var dataBytes, cfgBytes []byte
	var status string
	err = q.QueryRow(ctx, `
		SELECT id, data_model_id, payload_id, source_data_instance_id, transitioned, payload_config, data, status, deleted_at, created_at, updated_at
		FROM data_instances WHERE source_data_instance_id = $1 AND payload_id = $2
	`, sourceInstanceID, payloadID).Scan(&inst.ID, &inst.DataModelID, &inst.PayloadID, &inst.SourceDataInstanceID, &inst.Transitioned, &cfgBytes, &dataBytes, &status, &inst.DeletedAt, &inst.CreatedAt, &inst.UpdatedAt)
	if err != nil {
		return nil, repositories.MapPGError("find data instance by source and payload", err)
	}
	return hydrateScannedInstance(&inst, cfgBytes, dataBytes, status)
}

func (r *DataInstanceRepository) listInstancesByDataModelPostgres(ctx context.Context, dataModelID string, includeDeleted bool) ([]*models.DataInstance, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("list instances querier: %w", err)
	}
	query := `
		SELECT id, data_model_id, payload_id, source_data_instance_id, transitioned, payload_config, data, status, deleted_at, created_at, updated_at
		FROM data_instances WHERE data_model_id = $1`
	if !includeDeleted {
		query += ` AND status = 'active'`
	}
	query += ` ORDER BY created_at DESC`

	rows, err := q.Query(ctx, query, dataModelID)
	if err != nil {
		return nil, repositories.MapPGError("list data instances", err)
	}
	defer rows.Close()

	var items []*models.DataInstance
	for rows.Next() {
		var inst models.DataInstance
		var dataBytes, cfgBytes []byte
		var status string
		if err := rows.Scan(&inst.ID, &inst.DataModelID, &inst.PayloadID, &inst.SourceDataInstanceID, &inst.Transitioned, &cfgBytes, &dataBytes, &status, &inst.DeletedAt, &inst.CreatedAt, &inst.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan data instance: %w", err)
		}
		hydrated, err := hydrateScannedInstance(&inst, cfgBytes, dataBytes, status)
		if err != nil {
			return nil, err
		}
		items = append(items, hydrated)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate data instances: %w", err)
	}
	return items, nil
}

func hydrateScannedInstance(inst *models.DataInstance, cfgBytes, dataBytes []byte, status string) (*models.DataInstance, error) {
	inst.Status = models.LifecycleStatus(status)
	if len(cfgBytes) > 0 && string(cfgBytes) != "null" {
		var cfg models.PayloadConfiguration
		if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
			return nil, fmt.Errorf("unmarshal instance payload_config: %w", err)
		}
		inst.PayloadConfig = &cfg
	}
	if err := json.Unmarshal(dataBytes, &inst.Data); err != nil {
		return nil, fmt.Errorf("unmarshal instance data: %w", err)
	}
	if inst.Data == nil {
		inst.Data = map[string]any{}
	}
	return inst, nil
}

func (r *DataInstanceRepository) updateInstancePostgres(ctx context.Context, inst *models.DataInstance) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("update instance querier: %w", err)
	}
	dataBytes, err := json.Marshal(inst.Data)
	if err != nil {
		return fmt.Errorf("marshal instance data: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE data_instances SET transitioned = $2, data = $3, status = $4, deleted_at = $5, updated_at = $6 WHERE id = $1
	`, inst.ID, inst.Transitioned, dataBytes, string(inst.Status), inst.DeletedAt, inst.UpdatedAt)
	if err != nil {
		return repositories.MapPGError("update data instance", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update data instance: %w", models.ErrNotFound)
	}
	return nil
}

func (r *DataInstanceRepository) updateInstancesStatusByDataModelPostgres(ctx context.Context, dataModelID string, fromStatus, toStatus models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("update instances status querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		UPDATE data_instances SET status = $3, deleted_at = $4, updated_at = $5
		WHERE data_model_id = $1 AND status = $2
	`, dataModelID, string(fromStatus), string(toStatus), deletedAt, updatedAt)
	return repositories.MapPGError("update instances status by data model", err)
}

func (r *DataInstanceRepository) reserveUniqueValuePostgres(ctx context.Context, res *models.UniqueValueReservation) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("reserve unique value querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO unique_value_reservations (id, data_model_id, field_id, data_instance_id, normalized_value, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, res.ID, res.DataModelID, res.FieldID, res.DataInstanceID, res.NormalizedValue, res.CreatedAt)
	return repositories.MapPGError("reserve unique value", err)
}

func (r *DataInstanceRepository) deleteUniqueReservationsByInstanceAndFieldPostgres(ctx context.Context, instanceID, fieldID string) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("delete unique reservation querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		DELETE FROM unique_value_reservations WHERE data_instance_id = $1 AND field_id = $2
	`, instanceID, fieldID)
	return repositories.MapPGError("delete unique reservation", err)
}

func (r *DataInstanceRepository) createAppliedMandatePostgres(ctx context.Context, am *models.AppliedMandate) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("create applied mandate querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO applied_mandates (id, data_instance_id, transition_mandate_id, applied_at)
		VALUES ($1, $2, $3, $4)
	`, am.ID, am.DataInstanceID, am.TransitionMandateID, am.AppliedAt)
	return repositories.MapPGError("create applied mandate", err)
}

func (r *DataInstanceRepository) listAppliedMandatesByInstancePostgres(ctx context.Context, instanceID string) ([]*models.AppliedMandate, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("list applied mandates querier: %w", err)
	}
	rows, err := q.Query(ctx, `
		SELECT id, data_instance_id, transition_mandate_id, applied_at
		FROM applied_mandates WHERE data_instance_id = $1 ORDER BY applied_at ASC
	`, instanceID)
	if err != nil {
		return nil, repositories.MapPGError("list applied mandates", err)
	}
	defer rows.Close()

	var out []*models.AppliedMandate
	for rows.Next() {
		var am models.AppliedMandate
		if err := rows.Scan(&am.ID, &am.DataInstanceID, &am.TransitionMandateID, &am.AppliedAt); err != nil {
			return nil, fmt.Errorf("scan applied mandate: %w", err)
		}
		out = append(out, &am)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate applied mandates: %w", err)
	}
	return out, nil
}
