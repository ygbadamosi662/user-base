package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"user-base/internal/models"
	"user-base/internal/storage/dbs"
)

// DataModelRepository implements repositories.DataModelStore in PostgreSQL.
type DataModelRepository struct {
	pool *pgxpool.Pool
}

// NewDataModelRepository creates a new DataModelRepository.
func NewDataModelRepository(pool *pgxpool.Pool) *DataModelRepository {
	return &DataModelRepository{pool: pool}
}

func (r *DataModelRepository) Create(ctx context.Context, dm *models.DataModel) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("create data model querier: %w", err)
	}
	cfgBytes, err := json.Marshal(dm.PayloadConfig)
	if err != nil {
		return fmt.Errorf("marshal payload_config: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO data_models (id, owner_id, name, description, payload_config, status, deleted_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, dm.ID, dm.OwnerID, dm.Name, dm.Description, cfgBytes, string(dm.Status), dm.DeletedAt, dm.CreatedAt, dm.UpdatedAt)
	return mapPGError("create data model", err)
}

func (r *DataModelRepository) FindByID(ctx context.Context, id string) (*models.DataModel, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("find data model querier: %w", err)
	}
	var dm models.DataModel
	var status string
	var cfgBytes []byte
	err = q.QueryRow(ctx, `
		SELECT id, owner_id, name, description, payload_config, status, deleted_at, created_at, updated_at
		FROM data_models WHERE id = $1
	`, id).Scan(&dm.ID, &dm.OwnerID, &dm.Name, &dm.Description, &cfgBytes, &status, &dm.DeletedAt, &dm.CreatedAt, &dm.UpdatedAt)
	if err != nil {
		return nil, mapPGError("find data model", err)
	}
	if len(cfgBytes) > 0 {
		if err := json.Unmarshal(cfgBytes, &dm.PayloadConfig); err != nil {
			return nil, fmt.Errorf("unmarshal payload_config: %w", err)
		}
	}
	dm.Status = models.LifecycleStatus(status)
	return &dm, nil
}

func (r *DataModelRepository) ListByOwner(ctx context.Context, ownerID string, includeDeleted bool, limit, offset int) ([]*models.DataModel, int, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, 0, fmt.Errorf("list data models querier: %w", err)
	}

	where := `WHERE owner_id = $1`
	if !includeDeleted {
		where += ` AND status = 'active'`
	}

	var total int
	if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM data_models `+where, ownerID).Scan(&total); err != nil {
		return nil, 0, mapPGError("count data models", err)
	}

	rows, err := q.Query(ctx, `
		SELECT id, owner_id, name, description, payload_config, status, deleted_at, created_at, updated_at
		FROM data_models `+where+`
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, ownerID, limit, offset)
	if err != nil {
		return nil, 0, mapPGError("list data models", err)
	}
	defer rows.Close()

	var items []*models.DataModel
	for rows.Next() {
		var dm models.DataModel
		var status string
		var cfgBytes []byte
		if err := rows.Scan(&dm.ID, &dm.OwnerID, &dm.Name, &dm.Description, &cfgBytes, &status, &dm.DeletedAt, &dm.CreatedAt, &dm.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan data model: %w", err)
		}
		if len(cfgBytes) > 0 {
			if err := json.Unmarshal(cfgBytes, &dm.PayloadConfig); err != nil {
				return nil, 0, fmt.Errorf("unmarshal payload_config: %w", err)
			}
		}
		dm.Status = models.LifecycleStatus(status)
		items = append(items, &dm)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate data models: %w", err)
	}
	return items, total, nil
}

func (r *DataModelRepository) Update(ctx context.Context, dm *models.DataModel) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("update data model querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE data_models SET name = $2, description = $3, updated_at = $4 WHERE id = $1
	`, dm.ID, dm.Name, dm.Description, dm.UpdatedAt)
	if err != nil {
		return mapPGError("update data model", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update data model: %w", models.ErrNotFound)
	}
	return nil
}

func (r *DataModelRepository) UpdatePayloadConfig(ctx context.Context, id string, cfg models.PayloadConfiguration, updatedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("update payload config querier: %w", err)
	}
	cfgBytes, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal payload_config: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE data_models SET payload_config = $2, updated_at = $3 WHERE id = $1
	`, id, cfgBytes, updatedAt)
	if err != nil {
		return mapPGError("update payload config", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update payload config: %w", models.ErrNotFound)
	}
	return nil
}

func (r *DataModelRepository) UpdateOwner(ctx context.Context, id, newOwnerID string, updatedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("update data model owner querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE data_models SET owner_id = $2, updated_at = $3 WHERE id = $1
	`, id, newOwnerID, updatedAt)
	if err != nil {
		return mapPGError("update data model owner", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update data model owner: %w", models.ErrNotFound)
	}
	return nil
}

func (r *DataModelRepository) UpdateStatus(ctx context.Context, id string, status models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("update data model status querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE data_models SET status = $2, deleted_at = $3, updated_at = $4 WHERE id = $1
	`, id, string(status), deletedAt, updatedAt)
	if err != nil {
		return mapPGError("update data model status", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update data model status: %w", models.ErrNotFound)
	}
	return nil
}

func (r *DataModelRepository) CreateTransfer(ctx context.Context, tr *models.OwnershipTransfer) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("create transfer querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO ownership_transfers (id, data_model_id, from_owner_id, to_owner_id, status, expires_at, resolved_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, tr.ID, tr.DataModelID, tr.FromOwnerID, tr.ToOwnerID, string(tr.Status), tr.ExpiresAt, tr.ResolvedAt, tr.CreatedAt, tr.UpdatedAt)
	return mapPGError("create ownership transfer", err)
}

func (r *DataModelRepository) FindTransferByID(ctx context.Context, id string) (*models.OwnershipTransfer, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("find transfer querier: %w", err)
	}
	var tr models.OwnershipTransfer
	var status string
	err = q.QueryRow(ctx, `
		SELECT id, data_model_id, from_owner_id, to_owner_id, status, expires_at, resolved_at, created_at, updated_at
		FROM ownership_transfers WHERE id = $1
	`, id).Scan(&tr.ID, &tr.DataModelID, &tr.FromOwnerID, &tr.ToOwnerID, &status, &tr.ExpiresAt, &tr.ResolvedAt, &tr.CreatedAt, &tr.UpdatedAt)
	if err != nil {
		return nil, mapPGError("find ownership transfer", err)
	}
	tr.Status = models.OwnershipTransferStatus(status)
	return &tr, nil
}

func (r *DataModelRepository) FindPendingTransferByDataModel(ctx context.Context, dataModelID string) (*models.OwnershipTransfer, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("find pending transfer querier: %w", err)
	}
	var tr models.OwnershipTransfer
	var status string
	err = q.QueryRow(ctx, `
		SELECT id, data_model_id, from_owner_id, to_owner_id, status, expires_at, resolved_at, created_at, updated_at
		FROM ownership_transfers WHERE data_model_id = $1 AND status = 'pending'
	`, dataModelID).Scan(&tr.ID, &tr.DataModelID, &tr.FromOwnerID, &tr.ToOwnerID, &status, &tr.ExpiresAt, &tr.ResolvedAt, &tr.CreatedAt, &tr.UpdatedAt)
	if err != nil {
		return nil, mapPGError("find pending ownership transfer", err)
	}
	tr.Status = models.OwnershipTransferStatus(status)
	return &tr, nil
}

func (r *DataModelRepository) ListTransfersForMerchant(ctx context.Context, merchantID string, limit, offset int) ([]*models.OwnershipTransfer, int, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, 0, fmt.Errorf("list transfers querier: %w", err)
	}
	var total int
	if err := q.QueryRow(ctx, `
		SELECT COUNT(*) FROM ownership_transfers WHERE from_owner_id = $1 OR to_owner_id = $1
	`, merchantID).Scan(&total); err != nil {
		return nil, 0, mapPGError("count ownership transfers", err)
	}

	rows, err := q.Query(ctx, `
		SELECT id, data_model_id, from_owner_id, to_owner_id, status, expires_at, resolved_at, created_at, updated_at
		FROM ownership_transfers
		WHERE from_owner_id = $1 OR to_owner_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, merchantID, limit, offset)
	if err != nil {
		return nil, 0, mapPGError("list ownership transfers", err)
	}
	defer rows.Close()

	var items []*models.OwnershipTransfer
	for rows.Next() {
		var tr models.OwnershipTransfer
		var status string
		if err := rows.Scan(&tr.ID, &tr.DataModelID, &tr.FromOwnerID, &tr.ToOwnerID, &status, &tr.ExpiresAt, &tr.ResolvedAt, &tr.CreatedAt, &tr.UpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan ownership transfer: %w", err)
		}
		tr.Status = models.OwnershipTransferStatus(status)
		items = append(items, &tr)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate ownership transfers: %w", err)
	}
	return items, total, nil
}

func (r *DataModelRepository) UpdateTransferStatus(ctx context.Context, id string, status models.OwnershipTransferStatus, resolvedAt *time.Time, updatedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("update transfer status querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE ownership_transfers SET status = $2, resolved_at = $3, updated_at = $4 WHERE id = $1
	`, id, string(status), resolvedAt, updatedAt)
	if err != nil {
		return mapPGError("update transfer status", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update transfer status: %w", models.ErrNotFound)
	}
	return nil
}

func (r *DataModelRepository) CreateOwnershipHistory(ctx context.Context, h *models.OwnershipHistory) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("create ownership history querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO ownership_history (id, data_model_id, owner_id, previous_owner_id, transfer_id, started_at, ended_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, h.ID, h.DataModelID, h.OwnerID, h.PreviousOwnerID, h.TransferID, h.StartedAt, h.EndedAt, h.CreatedAt)
	return mapPGError("create ownership history", err)
}

func (r *DataModelRepository) CloseActiveOwnershipHistory(ctx context.Context, dataModelID string, endedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("close ownership history querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		UPDATE ownership_history SET ended_at = $2 WHERE data_model_id = $1 AND ended_at IS NULL
	`, dataModelID, endedAt)
	return mapPGError("close ownership history", err)
}

func (r *DataModelRepository) ListOwnershipHistory(ctx context.Context, dataModelID string) ([]*models.OwnershipHistory, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("list ownership history querier: %w", err)
	}
	rows, err := q.Query(ctx, `
		SELECT id, data_model_id, owner_id, previous_owner_id, transfer_id, started_at, ended_at, created_at
		FROM ownership_history WHERE data_model_id = $1 ORDER BY started_at ASC
	`, dataModelID)
	if err != nil {
		return nil, mapPGError("list ownership history", err)
	}
	defer rows.Close()

	var items []*models.OwnershipHistory
	for rows.Next() {
		var h models.OwnershipHistory
		if err := rows.Scan(&h.ID, &h.DataModelID, &h.OwnerID, &h.PreviousOwnerID, &h.TransferID, &h.StartedAt, &h.EndedAt, &h.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan ownership history: %w", err)
		}
		items = append(items, &h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ownership history: %w", err)
	}
	return items, nil
}

func (r *DataModelRepository) CreateChallenge(ctx context.Context, ch *models.ConfirmationChallenge) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("create challenge querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO confirmation_challenges (id, merchant_id, data_model_id, operation, token_hash, warning_message, expires_at, consumed_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, ch.ID, ch.MerchantID, ch.DataModelID, string(ch.Operation), ch.TokenHash, ch.WarningMessage, ch.ExpiresAt, ch.ConsumedAt, ch.CreatedAt)
	return mapPGError("create confirmation challenge", err)
}

func (r *DataModelRepository) FindChallengeByTokenHash(ctx context.Context, tokenHash string) (*models.ConfirmationChallenge, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("find challenge querier: %w", err)
	}
	var ch models.ConfirmationChallenge
	var op string
	err = q.QueryRow(ctx, `
		SELECT id, merchant_id, data_model_id, operation, token_hash, warning_message, expires_at, consumed_at, created_at
		FROM confirmation_challenges WHERE token_hash = $1
	`, tokenHash).Scan(&ch.ID, &ch.MerchantID, &ch.DataModelID, &op, &ch.TokenHash, &ch.WarningMessage, &ch.ExpiresAt, &ch.ConsumedAt, &ch.CreatedAt)
	if err != nil {
		return nil, mapPGError("find confirmation challenge", err)
	}
	ch.Operation = models.ConfirmationOperation(op)
	return &ch, nil
}

func (r *DataModelRepository) MarkChallengeConsumed(ctx context.Context, id string, consumedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("mark challenge consumed querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE confirmation_challenges SET consumed_at = $2 WHERE id = $1 AND consumed_at IS NULL
	`, id, consumedAt)
	if err != nil {
		return mapPGError("mark challenge consumed", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("mark challenge consumed: %w", models.ErrNotFound)
	}
	return nil
}

func (r *DataModelRepository) CreateAuditEvent(ctx context.Context, ev *models.AuditEvent) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("create audit event querier: %w", err)
	}
	metaBytes, err := json.Marshal(ev.Metadata)
	if err != nil {
		return fmt.Errorf("marshal audit metadata: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, entity_type, entity_id, action, metadata, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, ev.ID, ev.ActorID, ev.EntityType, ev.EntityID, ev.Action, metaBytes, ev.CreatedAt)
	return mapPGError("create audit event", err)
}
