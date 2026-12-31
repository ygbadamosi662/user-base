package payload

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

func (r *PayloadRepository) savePostgres(ctx context.Context, dto SavePayloadDTO) (*models.Payload, error) {
	id := strings.TrimSpace(dto.ID)
	if id == "" {
		id = uuid.NewString()
	}
	status := dto.Status
	if status == "" {
		status = models.StatusActive
	}
	now := time.Now().UTC()
	p := &models.Payload{
		ID:          id,
		DataModelID: dto.DataModelID,
		Name:        dto.Name,
		Description: dto.Description,
		Status:      status,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := r.createPayloadPostgres(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (r *PayloadRepository) findByFilterPostgres(ctx context.Context, filter PayloadFilter) (*repositories.PaginationDTO[*models.Payload], error) {
	items, err := r.listPayloadsByDataModelPostgres(ctx, filter.DataModelID, filter.IncludeDeleted)
	if err != nil {
		return nil, err
	}
	return &repositories.PaginationDTO[*models.Payload]{
		Items: items,
		Meta:  repositories.PaginationMeta{Total: int64(len(items)), TotalPages: 1, Page: 1, Size: len(items)},
	}, nil
}

func (r *PayloadRepository) createPayloadPostgres(ctx context.Context, p *models.Payload) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("create payload querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO payloads (id, data_model_id, name, description, versioned, version, source_payload_id, frozen_at, status, deleted_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`, p.ID, p.DataModelID, p.Name, p.Description, p.Versioned, p.Version, p.SourcePayloadID, p.FrozenAt, string(p.Status), p.DeletedAt, p.CreatedAt, p.UpdatedAt)
	return repositories.MapPGError("create payload", err)
}

func (r *PayloadRepository) findPayloadByIDPostgres(ctx context.Context, id string) (*models.Payload, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("find payload querier: %w", err)
	}
	var p models.Payload
	var status string
	err = q.QueryRow(ctx, `
		SELECT id, data_model_id, name, description, versioned, version, source_payload_id, frozen_at, status, deleted_at, created_at, updated_at
		FROM payloads WHERE id = $1
	`, id).Scan(&p.ID, &p.DataModelID, &p.Name, &p.Description, &p.Versioned, &p.Version, &p.SourcePayloadID, &p.FrozenAt, &status, &p.DeletedAt, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, repositories.MapPGError("find payload", err)
	}
	p.Status = models.LifecycleStatus(status)
	if err := r.hydratePayloadChildrenPostgres(ctx, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PayloadRepository) listPayloadsByDataModelPostgres(ctx context.Context, dataModelID string, includeDeleted bool) ([]*models.Payload, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("list payloads querier: %w", err)
	}
	query := `
		SELECT id, data_model_id, name, description, versioned, version, source_payload_id, frozen_at, status, deleted_at, created_at, updated_at
		FROM payloads WHERE data_model_id = $1`
	if !includeDeleted {
		query += ` AND status = 'active'`
	}
	query += ` ORDER BY created_at ASC`

	rows, err := q.Query(ctx, query, dataModelID)
	if err != nil {
		return nil, repositories.MapPGError("list payloads", err)
	}
	defer rows.Close()

	var payloads []*models.Payload
	for rows.Next() {
		var p models.Payload
		var status string
		if err := rows.Scan(&p.ID, &p.DataModelID, &p.Name, &p.Description, &p.Versioned, &p.Version, &p.SourcePayloadID, &p.FrozenAt, &status, &p.DeletedAt, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan payload: %w", err)
		}
		p.Status = models.LifecycleStatus(status)
		payloads = append(payloads, &p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate payloads: %w", err)
	}
	for _, p := range payloads {
		if err := r.hydratePayloadChildrenPostgres(ctx, p); err != nil {
			return nil, err
		}
	}
	return payloads, nil
}

func (r *PayloadRepository) hydratePayloadChildrenPostgres(ctx context.Context, p *models.Payload) error {
	fields, err := r.listFieldsByPayloadPostgres(ctx, p.ID)
	if err != nil {
		return fmt.Errorf("load fields for payload %s: %w", p.ID, err)
	}
	p.Fields = make([]models.Field, 0, len(fields))
	for _, f := range fields {
		p.Fields = append(p.Fields, *f)
	}
	mandates, err := r.listTransitionMandatesByPayloadPostgres(ctx, p.ID)
	if err != nil {
		return fmt.Errorf("load transition mandates for payload %s: %w", p.ID, err)
	}
	p.TransitionMandates = make([]models.TransitionMandate, 0, len(mandates))
	for _, m := range mandates {
		p.TransitionMandates = append(p.TransitionMandates, *m)
	}
	return nil
}

func (r *PayloadRepository) updatePayloadPostgres(ctx context.Context, p *models.Payload) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("update payload querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE payloads SET name = $2, description = $3, updated_at = $4 WHERE id = $1
	`, p.ID, p.Name, p.Description, p.UpdatedAt)
	if err != nil {
		return repositories.MapPGError("update payload", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update payload: %w", models.ErrNotFound)
	}
	return nil
}

func (r *PayloadRepository) versionPayloadPostgres(ctx context.Context, payloadID string, version int, frozenAt, updatedAt time.Time) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("version payload querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE payloads SET versioned = TRUE, version = $2, frozen_at = $3, updated_at = $4
		WHERE id = $1 AND versioned = FALSE
	`, payloadID, version, frozenAt, updatedAt)
	if err != nil {
		return repositories.MapPGError("version payload", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("version payload: %w", models.ErrConflict)
	}
	return nil
}

func (r *PayloadRepository) nextPayloadVersionPostgres(ctx context.Context, dataModelID string) (int, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return 0, fmt.Errorf("next payload version querier: %w", err)
	}
	var maxVer int
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) FROM payloads WHERE data_model_id = $1
	`, dataModelID).Scan(&maxVer); err != nil {
		return 0, repositories.MapPGError("next payload version", err)
	}
	return maxVer + 1, nil
}

func (r *PayloadRepository) softDeletePayloadPostgres(ctx context.Context, payloadID string, deletedAt, updatedAt time.Time) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("soft delete payload querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE payloads SET status = 'deleted', deleted_at = $2, updated_at = $3
		WHERE id = $1 AND status = 'active' AND versioned = FALSE
	`, payloadID, deletedAt, updatedAt)
	if err != nil {
		return repositories.MapPGError("soft delete payload", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("soft delete payload: %w", models.ErrConflict)
	}
	return nil
}

func (r *PayloadRepository) updatePayloadsStatusByDataModelPostgres(ctx context.Context, dataModelID string, fromStatus, toStatus models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("update payloads status querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		UPDATE payloads SET status = $3, deleted_at = $4, updated_at = $5
		WHERE data_model_id = $1 AND status = $2
	`, dataModelID, string(fromStatus), string(toStatus), deletedAt, updatedAt)
	return repositories.MapPGError("update payloads status by data model", err)
}

func (r *PayloadRepository) createFieldPostgres(ctx context.Context, f *models.Field) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("create field querier: %w", err)
	}
	var defBytes []byte
	if f.DefaultValue != nil {
		defBytes, err = json.Marshal(f.DefaultValue)
		if err != nil {
			return fmt.Errorf("marshal field default_value: %w", err)
		}
	}
	cfgBytes, err := json.Marshal(f.TypeConfig)
	if err != nil {
		return fmt.Errorf("marshal field type_config: %w", err)
	}
	stableID := f.EffectiveStableID()
	_, err = q.Exec(ctx, `
		INSERT INTO payload_fields (
			id, stable_id, payload_id, name, description, field_type, required, is_unique,
			can_be_edited_after_creation, default_value, type_config, display_order, status, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
	`, f.ID, stableID, f.PayloadID, f.Name, f.Description, string(f.FieldType), f.Required, f.IsUnique,
		f.CanBeEditedAfterCreation, defBytes, cfgBytes, f.DisplayOrder, string(f.Status), f.CreatedAt, f.UpdatedAt)
	return repositories.MapPGError("create payload field", err)
}

func (r *PayloadRepository) findFieldByIDPostgres(ctx context.Context, id string) (*models.Field, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("find field querier: %w", err)
	}
	row := q.QueryRow(ctx, `
		SELECT id, stable_id, payload_id, name, description, field_type, required, is_unique,
			   can_be_edited_after_creation, default_value, type_config, display_order, status, created_at, updated_at
		FROM payload_fields WHERE id = $1
	`, id)
	return scanField(row)
}

func (r *PayloadRepository) listFieldsByPayloadPostgres(ctx context.Context, payloadID string) ([]*models.Field, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("list fields querier: %w", err)
	}
	rows, err := q.Query(ctx, `
		SELECT id, stable_id, payload_id, name, description, field_type, required, is_unique,
			   can_be_edited_after_creation, default_value, type_config, display_order, status, created_at, updated_at
		FROM payload_fields
		WHERE payload_id = $1 AND status = 'active'
		ORDER BY display_order ASC, created_at ASC
	`, payloadID)
	if err != nil {
		return nil, repositories.MapPGError("list payload fields", err)
	}
	defer rows.Close()

	var fields []*models.Field
	for rows.Next() {
		f, err := scanField(rows)
		if err != nil {
			return nil, err
		}
		fields = append(fields, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate payload fields: %w", err)
	}
	return fields, nil
}

func (r *PayloadRepository) updateFieldPostgres(ctx context.Context, f *models.Field) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("update field querier: %w", err)
	}
	var defBytes []byte
	if f.DefaultValue != nil {
		defBytes, err = json.Marshal(f.DefaultValue)
		if err != nil {
			return fmt.Errorf("marshal field default_value: %w", err)
		}
	}
	cfgBytes, err := json.Marshal(f.TypeConfig)
	if err != nil {
		return fmt.Errorf("marshal field type_config: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE payload_fields SET
			name = $2, description = $3, field_type = $4, required = $5, is_unique = $6,
			can_be_edited_after_creation = $7, default_value = $8, type_config = $9,
			display_order = $10, updated_at = $11
		WHERE id = $1 AND status = 'active'
	`, f.ID, f.Name, f.Description, string(f.FieldType), f.Required, f.IsUnique,
		f.CanBeEditedAfterCreation, defBytes, cfgBytes, f.DisplayOrder, f.UpdatedAt)
	if err != nil {
		return repositories.MapPGError("update payload field", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update payload field: %w", models.ErrNotFound)
	}
	return nil
}

func (r *PayloadRepository) reorderFieldsPostgres(ctx context.Context, payloadID string, fieldOrder map[string]int, updatedAt time.Time) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("reorder fields querier: %w", err)
	}
	for fieldID, order := range fieldOrder {
		tag, err := q.Exec(ctx, `
			UPDATE payload_fields SET display_order = $3, updated_at = $4
			WHERE id = $1 AND payload_id = $2 AND status = 'active'
		`, fieldID, payloadID, order, updatedAt)
		if err != nil {
			return repositories.MapPGError("reorder payload field", err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("reorder payload field %s: %w", fieldID, models.ErrNotFound)
		}
	}
	return nil
}

func (r *PayloadRepository) softDeleteFieldPostgres(ctx context.Context, fieldID string, updatedAt time.Time) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("soft delete field querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE payload_fields SET status = 'deleted', updated_at = $2
		WHERE id = $1 AND status = 'active'
	`, fieldID, updatedAt)
	if err != nil {
		return repositories.MapPGError("soft delete payload field", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("soft delete payload field: %w", models.ErrNotFound)
	}
	return nil
}

type scannableRow interface {
	Scan(dest ...any) error
}

func scanField(row scannableRow) (*models.Field, error) {
	var f models.Field
	var ft, status string
	var defBytes, cfgBytes []byte
	err := row.Scan(
		&f.ID, &f.StableID, &f.PayloadID, &f.Name, &f.Description, &ft, &f.Required, &f.IsUnique,
		&f.CanBeEditedAfterCreation, &defBytes, &cfgBytes, &f.DisplayOrder, &status, &f.CreatedAt, &f.UpdatedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("scan payload field", err)
	}
	if f.StableID == "" {
		f.StableID = f.ID
	}
	f.FieldType = models.FieldType(ft)
	f.Status = models.LifecycleStatus(status)
	if len(defBytes) > 0 && string(defBytes) != "null" {
		if err := json.Unmarshal(defBytes, &f.DefaultValue); err != nil {
			return nil, fmt.Errorf("unmarshal field default_value: %w", err)
		}
	}
	if len(cfgBytes) > 0 && string(cfgBytes) != "null" {
		if err := json.Unmarshal(cfgBytes, &f.TypeConfig); err != nil {
			return nil, fmt.Errorf("unmarshal field type_config: %w", err)
		}
	}
	return &f, nil
}

func (r *PayloadRepository) createTransitionMandatePostgres(ctx context.Context, m *models.TransitionMandate) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("create transition mandate querier: %w", err)
	}
	var defBytes []byte
	if m.DefaultValue != nil {
		defBytes, err = json.Marshal(m.DefaultValue)
		if err != nil {
			return fmt.Errorf("marshal mandate default_value: %w", err)
		}
	}
	metaBytes, err := json.Marshal(m.Metadata)
	if err != nil {
		return fmt.Errorf("marshal mandate metadata: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO transition_mandates (id, payload_id, target_field_id, required, default_value, metadata, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, m.ID, m.PayloadID, m.TargetFieldID, m.Required, defBytes, metaBytes, m.CreatedAt, m.UpdatedAt)
	return repositories.MapPGError("create transition mandate", err)
}

func (r *PayloadRepository) findTransitionMandateByIDPostgres(ctx context.Context, id string) (*models.TransitionMandate, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("find transition mandate querier: %w", err)
	}
	row := q.QueryRow(ctx, `
		SELECT id, payload_id, target_field_id, required, default_value, metadata, created_at, updated_at
		FROM transition_mandates WHERE id = $1
	`, id)
	return scanTransitionMandate(row)
}

func (r *PayloadRepository) listTransitionMandatesByPayloadPostgres(ctx context.Context, payloadID string) ([]*models.TransitionMandate, error) {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return nil, fmt.Errorf("list transition mandates querier: %w", err)
	}
	rows, err := q.Query(ctx, `
		SELECT id, payload_id, target_field_id, required, default_value, metadata, created_at, updated_at
		FROM transition_mandates WHERE payload_id = $1 ORDER BY created_at ASC
	`, payloadID)
	if err != nil {
		return nil, repositories.MapPGError("list transition mandates", err)
	}
	defer rows.Close()

	var out []*models.TransitionMandate
	for rows.Next() {
		m, err := scanTransitionMandate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate transition mandates: %w", err)
	}
	return out, nil
}

func (r *PayloadRepository) updateTransitionMandatePostgres(ctx context.Context, m *models.TransitionMandate) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("update transition mandate querier: %w", err)
	}
	var defBytes []byte
	if m.DefaultValue != nil {
		defBytes, err = json.Marshal(m.DefaultValue)
		if err != nil {
			return fmt.Errorf("marshal mandate default_value: %w", err)
		}
	}
	metaBytes, err := json.Marshal(m.Metadata)
	if err != nil {
		return fmt.Errorf("marshal mandate metadata: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE transition_mandates SET required = $2, default_value = $3, metadata = $4, updated_at = $5
		WHERE id = $1
	`, m.ID, m.Required, defBytes, metaBytes, m.UpdatedAt)
	if err != nil {
		return repositories.MapPGError("update transition mandate", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update transition mandate: %w", models.ErrNotFound)
	}
	return nil
}

func (r *PayloadRepository) deleteTransitionMandatePostgres(ctx context.Context, id string) error {
	q, err := dbs.GetExecutor(ctx, r.driver.Postgres)
	if err != nil {
		return fmt.Errorf("delete transition mandate querier: %w", err)
	}
	tag, err := q.Exec(ctx, `DELETE FROM transition_mandates WHERE id = $1`, id)
	if err != nil {
		return repositories.MapPGError("delete transition mandate", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("delete transition mandate: %w", models.ErrNotFound)
	}
	return nil
}

func scanTransitionMandate(row scannableRow) (*models.TransitionMandate, error) {
	var m models.TransitionMandate
	var defBytes, metaBytes []byte
	if err := row.Scan(&m.ID, &m.PayloadID, &m.TargetFieldID, &m.Required, &defBytes, &metaBytes, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return nil, repositories.MapPGError("scan transition mandate", err)
	}
	if len(defBytes) > 0 && string(defBytes) != "null" {
		if err := json.Unmarshal(defBytes, &m.DefaultValue); err != nil {
			return nil, fmt.Errorf("unmarshal mandate default_value: %w", err)
		}
	}
	if len(metaBytes) > 0 && string(metaBytes) != "null" {
		if err := json.Unmarshal(metaBytes, &m.Metadata); err != nil {
			return nil, fmt.Errorf("unmarshal mandate metadata: %w", err)
		}
	}
	return &m, nil
}
