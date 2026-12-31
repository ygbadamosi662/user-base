package datamodel

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"user-base/internal/models"
	"user-base/internal/storage/repositories"
	dataInstanceRepo "user-base/internal/storage/repositories/data_instance"
	dataModelRepo "user-base/internal/storage/repositories/data_model"
	merchantRepo "user-base/internal/storage/repositories/merchant"
	payloadRepo "user-base/internal/storage/repositories/payload"
)

const (
	defaultTransferTTL  = 7 * 24 * time.Hour
	defaultChallengeTTL = 10 * time.Minute
	defaultPageLimit    = 20
	maxPageLimit        = 100
)

// Service manages DataModel lifecycle, ownership transfers, and two-step delete/restore ceremonies.
type Service struct {
	dmStore       dataModelRepo.DataModelStore
	merchantStore merchantRepo.MerchantStore
	payloadStore  payloadRepo.PayloadStore
	instanceStore dataInstanceRepo.DataInstanceStore
	txMgr         repositories.TxManager
	nowFn         func() time.Time
}

// NewService creates a new datamodel Service.
func NewService(
	dmStore dataModelRepo.DataModelStore,
	merchantStore merchantRepo.MerchantStore,
	payloadStore payloadRepo.PayloadStore,
	instanceStore dataInstanceRepo.DataInstanceStore,
	txMgr repositories.TxManager,
) *Service {
	return &Service{
		dmStore:       dmStore,
		merchantStore: merchantStore,
		payloadStore:  payloadStore,
		instanceStore: instanceStore,
		txMgr:         txMgr,
		nowFn:         time.Now,
	}
}

// CreateDataModelRequest holds inputs for creating a DataModel.
type CreateDataModelRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// CreateDataModel creates a DataModel owned by the authenticated merchant and records initial ownership history.
func (s *Service) CreateDataModel(ctx context.Context, ownerID string, req CreateDataModelRequest) (*models.DataModel, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		verrs := &models.ValidationErrors{}
		verrs.Add("name", "required", "DataModel name is required")
		return nil, verrs
	}
	if _, err := s.merchantStore.FindMerchantByID(ctx, ownerID); err != nil {
		return nil, fmt.Errorf("verify owner merchant: %w", err)
	}

	now := s.nowFn().UTC()
	dm := &models.DataModel{
		ID:          uuid.NewString(),
		OwnerID:     ownerID,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Status:      models.StatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.dmStore.Create(txCtx, dm); err != nil {
			return err
		}
		if err := s.dmStore.CreateOwnershipHistory(txCtx, &models.OwnershipHistory{
			ID:          uuid.NewString(),
			DataModelID: dm.ID,
			OwnerID:     ownerID,
			StartedAt:   now,
			CreatedAt:   now,
		}); err != nil {
			return err
		}
		return s.dmStore.CreateAuditEvent(txCtx, &models.AuditEvent{
			ID:         uuid.NewString(),
			ActorID:    ownerID,
			EntityType: "data_model",
			EntityID:   dm.ID,
			Action:     "created",
			Metadata:   map[string]any{"name": dm.Name},
			CreatedAt:  now,
		})
	})
	if err != nil {
		return nil, fmt.Errorf("create data model: %w", err)
	}
	return dm, nil
}

// GetDataModel retrieves a DataModel owned by callerID.
func (s *Service) GetDataModel(ctx context.Context, callerID, dataModelID string) (*models.DataModel, error) {
	dm, err := s.dmStore.FindByID(ctx, strings.TrimSpace(dataModelID))
	if err != nil {
		return nil, err
	}
	if dm.OwnerID != callerID {
		return nil, fmt.Errorf("caller does not own DataModel %s: %w", dm.ID, models.ErrForbidden)
	}
	return dm, nil
}

// ListDataModels returns paginated DataModels owned by callerID.
func (s *Service) ListDataModels(ctx context.Context, callerID string, includeDeleted bool, limit, offset int) ([]*models.DataModel, int, int, int, error) {
	limit, offset = normalizePagination(limit, offset)
	items, total, err := s.dmStore.ListByOwner(ctx, callerID, includeDeleted, limit, offset)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	return items, total, limit, offset, nil
}

// UpdateDataModelRequest updates DataModel metadata.
type UpdateDataModelRequest struct {
	DataModelID string `json:"data_model_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// UpdateDataModel updates an active DataModel owned by callerID.
func (s *Service) UpdateDataModel(ctx context.Context, callerID string, req UpdateDataModelRequest) (*models.DataModel, error) {
	dm, err := s.GetDataModel(ctx, callerID, req.DataModelID)
	if err != nil {
		return nil, err
	}
	if dm.Status != models.StatusActive {
		return nil, fmt.Errorf("cannot update deleted DataModel: %w", models.ErrConflict)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		verrs := &models.ValidationErrors{}
		verrs.Add("name", "required", "DataModel name is required")
		return nil, verrs
	}

	dm.Name = name
	dm.Description = strings.TrimSpace(req.Description)
	dm.UpdatedAt = s.nowFn().UTC()
	if err := s.dmStore.UpdateModel(ctx, dm); err != nil {
		return nil, err
	}
	return dm, nil
}

// ConfigurePayloadsRequest updates a DataModel's operational, unconfigured, and read Payload configuration.
type ConfigurePayloadsRequest struct {
	DataModelID                string                              `json:"data_model_id"`
	ConfiguredPayloadVersion   *string                             `json:"configured_payload_version,omitempty"`
	UnconfiguredPayloadVersion *string                             `json:"unconfigured_payload_version,omitempty"`
	ReadPayloadVersion         *string                             `json:"read_payload_version,omitempty"`
	AutoTransitionPoints       []models.TransitionInteractionPoint `json:"auto_transition_points,omitempty"`
}

// ConfigurePayloads validates and atomically updates DataModel.PayloadConfig with an audit event.
func (s *Service) ConfigurePayloads(ctx context.Context, callerID string, req ConfigurePayloadsRequest) (*models.DataModel, error) {
	var updated *models.DataModel
	err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		dm, err := s.GetDataModel(txCtx, callerID, req.DataModelID)
		if err != nil {
			return err
		}
		if dm.Status != models.StatusActive {
			return fmt.Errorf("cannot configure payloads on deleted DataModel: %w", models.ErrConflict)
		}

		if req.ConfiguredPayloadVersion != nil && strings.TrimSpace(*req.ConfiguredPayloadVersion) != "" {
			p, err := s.payloadStore.FindPayloadByID(txCtx, strings.TrimSpace(*req.ConfiguredPayloadVersion))
			if err != nil {
				return fmt.Errorf("configured_payload_version: %w", err)
			}
			if p.DataModelID != dm.ID || p.Status != models.StatusActive {
				return fmt.Errorf("configured_payload_version must belong to active DataModel: %w", models.ErrValidation)
			}
			if !p.Versioned {
				return fmt.Errorf("only a versioned Payload can become configured_payload_version: %w", models.ErrValidation)
			}
		}

		if req.UnconfiguredPayloadVersion != nil && strings.TrimSpace(*req.UnconfiguredPayloadVersion) != "" {
			p, err := s.payloadStore.FindPayloadByID(txCtx, strings.TrimSpace(*req.UnconfiguredPayloadVersion))
			if err != nil {
				return fmt.Errorf("unconfigured_payload_version: %w", err)
			}
			if p.DataModelID != dm.ID || p.Status != models.StatusActive {
				return fmt.Errorf("unconfigured_payload_version must belong to active DataModel: %w", models.ErrValidation)
			}
		}

		if req.ReadPayloadVersion != nil && strings.TrimSpace(*req.ReadPayloadVersion) != "" {
			p, err := s.payloadStore.FindPayloadByID(txCtx, strings.TrimSpace(*req.ReadPayloadVersion))
			if err != nil {
				return fmt.Errorf("read_payload_version: %w", err)
			}
			if p.DataModelID != dm.ID || p.Status != models.StatusActive {
				return fmt.Errorf("read_payload_version must belong to active DataModel: %w", models.ErrValidation)
			}
		}

		cfg := models.PayloadConfiguration{
			ConfiguredPayloadVersion:   req.ConfiguredPayloadVersion,
			UnconfiguredPayloadVersion: req.UnconfiguredPayloadVersion,
			ReadPayloadVersion:         req.ReadPayloadVersion,
			AutoTransitionPoints:       req.AutoTransitionPoints,
		}
		now := s.nowFn().UTC()
		if err := s.dmStore.UpdatePayloadConfig(txCtx, dm.ID, cfg, now); err != nil {
			return err
		}
		if err := s.dmStore.CreateAuditEvent(txCtx, &models.AuditEvent{
			ID:         uuid.NewString(),
			ActorID:    callerID,
			EntityType: "data_model",
			EntityID:   dm.ID,
			Action:     "payload_config_updated",
			Metadata: map[string]any{
				"configured_payload_version":   cfg.ConfiguredPayloadVersion,
				"unconfigured_payload_version": cfg.UnconfiguredPayloadVersion,
				"read_payload_version":         cfg.ReadPayloadVersion,
				"auto_transition_points":       cfg.AutoTransitionPoints,
			},
			CreatedAt: now,
		}); err != nil {
			return err
		}
		dm.PayloadConfig = cfg
		dm.UpdatedAt = now
		updated = dm
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// ProposeTransferRequest proposes transferring a DataModel to another merchant.
type ProposeTransferRequest struct {
	DataModelID string `json:"data_model_id"`
	ToOwnerID   string `json:"to_owner_id"`
}

// ProposeOwnershipTransfer creates a pending transfer proposal without changing current ownership.
func (s *Service) ProposeOwnershipTransfer(ctx context.Context, callerID string, req ProposeTransferRequest) (*models.OwnershipTransfer, error) {
	dm, err := s.GetDataModel(ctx, callerID, req.DataModelID)
	if err != nil {
		return nil, err
	}
	if dm.Status != models.StatusActive {
		return nil, fmt.Errorf("cannot transfer a deleted DataModel: %w", models.ErrConflict)
	}
	toOwnerID := strings.TrimSpace(req.ToOwnerID)
	if toOwnerID == "" || toOwnerID == callerID {
		return nil, fmt.Errorf("to_owner_id must be another active merchant: %w", models.ErrValidation)
	}
	target, err := s.merchantStore.FindMerchantByID(ctx, toOwnerID)
	if err != nil {
		return nil, fmt.Errorf("lookup receiving merchant: %w", err)
	}
	if target.Status != models.MerchantStatusActive {
		return nil, fmt.Errorf("receiving merchant is not active: %w", models.ErrValidation)
	}

	existing, err := s.dmStore.FindPendingTransferByDataModel(ctx, dm.ID)
	if err == nil && existing != nil {
		if existing.ExpiresAt.After(s.nowFn().UTC()) {
			return nil, fmt.Errorf("DataModel already has a pending ownership transfer: %w", models.ErrConflict)
		}
		now := s.nowFn().UTC()
		if expErr := s.dmStore.UpdateTransferStatus(ctx, existing.ID, models.TransferExpired, &now, now); expErr != nil {
			return nil, expErr
		}
	} else if err != nil && !errors.Is(err, models.ErrNotFound) {
		return nil, err
	}

	now := s.nowFn().UTC()
	tr := &models.OwnershipTransfer{
		ID:          uuid.NewString(),
		DataModelID: dm.ID,
		FromOwnerID: callerID,
		ToOwnerID:   toOwnerID,
		Status:      models.TransferPending,
		ExpiresAt:   now.Add(defaultTransferTTL),
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.dmStore.CreateTransfer(txCtx, tr); err != nil {
			return err
		}
		return s.dmStore.CreateAuditEvent(txCtx, &models.AuditEvent{
			ID:         uuid.NewString(),
			ActorID:    callerID,
			EntityType: "ownership_transfer",
			EntityID:   tr.ID,
			Action:     "proposed",
			Metadata:   map[string]any{"data_model_id": dm.ID, "to_owner_id": toOwnerID},
			CreatedAt:  now,
		})
	}); err != nil {
		return nil, fmt.Errorf("propose ownership transfer: %w", err)
	}
	return tr, nil
}

// AcceptOwnershipTransfer completes a pending transfer when explicitly accepted by the receiving owner.
func (s *Service) AcceptOwnershipTransfer(ctx context.Context, callerID, transferID string) (*models.OwnershipTransfer, error) {
	var updated *models.OwnershipTransfer
	err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		tr, err := s.dmStore.FindTransferByID(txCtx, strings.TrimSpace(transferID))
		if err != nil {
			return err
		}
		if tr.ToOwnerID != callerID {
			return fmt.Errorf("only the receiving owner can accept this transfer: %w", models.ErrForbidden)
		}
		if tr.Status != models.TransferPending {
			return fmt.Errorf("transfer is not pending (status=%s): %w", tr.Status, models.ErrConflict)
		}
		now := s.nowFn().UTC()
		if !tr.ExpiresAt.After(now) {
			if expErr := s.dmStore.UpdateTransferStatus(txCtx, tr.ID, models.TransferExpired, &now, now); expErr != nil {
				return expErr
			}
			return fmt.Errorf("transfer proposal has expired: %w", models.ErrConflict)
		}
		dm, err := s.dmStore.FindByID(txCtx, tr.DataModelID)
		if err != nil {
			return err
		}
		if dm.Status != models.StatusActive {
			return fmt.Errorf("cannot accept transfer for deleted DataModel: %w", models.ErrConflict)
		}

		if err := s.dmStore.UpdateOwner(txCtx, dm.ID, callerID, now); err != nil {
			return err
		}
		if err := s.dmStore.CloseActiveOwnershipHistory(txCtx, dm.ID, now); err != nil {
			return err
		}
		prevOwner := tr.FromOwnerID
		if err := s.dmStore.CreateOwnershipHistory(txCtx, &models.OwnershipHistory{
			ID:              uuid.NewString(),
			DataModelID:     dm.ID,
			OwnerID:         callerID,
			PreviousOwnerID: &prevOwner,
			TransferID:      &tr.ID,
			StartedAt:       now,
			CreatedAt:       now,
		}); err != nil {
			return err
		}
		if err := s.dmStore.UpdateTransferStatus(txCtx, tr.ID, models.TransferAccepted, &now, now); err != nil {
			return err
		}
		if err := s.dmStore.CreateAuditEvent(txCtx, &models.AuditEvent{
			ID:         uuid.NewString(),
			ActorID:    callerID,
			EntityType: "ownership_transfer",
			EntityID:   tr.ID,
			Action:     "accepted",
			Metadata:   map[string]any{"data_model_id": dm.ID, "from_owner_id": tr.FromOwnerID, "to_owner_id": callerID},
			CreatedAt:  now,
		}); err != nil {
			return err
		}

		tr.Status = models.TransferAccepted
		tr.ResolvedAt = &now
		tr.UpdatedAt = now
		updated = tr
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// RejectOwnershipTransfer rejects a pending transfer by the receiving owner.
func (s *Service) RejectOwnershipTransfer(ctx context.Context, callerID, transferID string) (*models.OwnershipTransfer, error) {
	return s.resolveTransfer(ctx, callerID, transferID, true, models.TransferRejected, "rejected")
}

// CancelOwnershipTransfer cancels a pending transfer by the proposing owner.
func (s *Service) CancelOwnershipTransfer(ctx context.Context, callerID, transferID string) (*models.OwnershipTransfer, error) {
	return s.resolveTransfer(ctx, callerID, transferID, false, models.TransferCancelled, "cancelled")
}

func (s *Service) resolveTransfer(ctx context.Context, callerID, transferID string, receiverAction bool, targetStatus models.OwnershipTransferStatus, auditAction string) (*models.OwnershipTransfer, error) {
	var updated *models.OwnershipTransfer
	err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		tr, err := s.dmStore.FindTransferByID(txCtx, strings.TrimSpace(transferID))
		if err != nil {
			return err
		}
		if receiverAction && tr.ToOwnerID != callerID {
			return fmt.Errorf("only the receiving owner can reject this transfer: %w", models.ErrForbidden)
		}
		if !receiverAction && tr.FromOwnerID != callerID {
			return fmt.Errorf("only the proposing owner can cancel this transfer: %w", models.ErrForbidden)
		}
		if tr.Status != models.TransferPending {
			return fmt.Errorf("transfer is not pending: %w", models.ErrConflict)
		}
		now := s.nowFn().UTC()
		if err := s.dmStore.UpdateTransferStatus(txCtx, tr.ID, targetStatus, &now, now); err != nil {
			return err
		}
		if err := s.dmStore.CreateAuditEvent(txCtx, &models.AuditEvent{
			ID:         uuid.NewString(),
			ActorID:    callerID,
			EntityType: "ownership_transfer",
			EntityID:   tr.ID,
			Action:     auditAction,
			Metadata:   map[string]any{"data_model_id": tr.DataModelID},
			CreatedAt:  now,
		}); err != nil {
			return err
		}
		tr.Status = targetStatus
		tr.ResolvedAt = &now
		tr.UpdatedAt = now
		updated = tr
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// ListTransfers returns paginated ownership transfers involving callerID.
func (s *Service) ListTransfers(ctx context.Context, callerID string, limit, offset int) ([]*models.OwnershipTransfer, int, int, int, error) {
	limit, offset = normalizePagination(limit, offset)
	items, total, err := s.dmStore.ListTransfersForMerchant(ctx, callerID, limit, offset)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	return items, total, limit, offset, nil
}

// ListOwnershipHistory returns ownership provenance records for a DataModel owned by callerID.
func (s *Service) ListOwnershipHistory(ctx context.Context, callerID, dataModelID string) ([]*models.OwnershipHistory, error) {
	if _, err := s.GetDataModel(ctx, callerID, dataModelID); err != nil {
		return nil, err
	}
	return s.dmStore.ListOwnershipHistory(ctx, dataModelID)
}

// ChallengeResponse returns a warning message and one-time confirmation token for delete/restore ceremonies.
type ChallengeResponse struct {
	DataModelID       string                       `json:"data_model_id"`
	Operation         models.ConfirmationOperation `json:"operation"`
	WarningMessage    string                       `json:"warning_message"`
	ConfirmationToken string                       `json:"confirmation_token"`
	ExpiresAt         time.Time                    `json:"expires_at"`
}

// InitiateDeleteDataModel validates lifecycle conditions and issues a one-time confirmation challenge.
func (s *Service) InitiateDeleteDataModel(ctx context.Context, callerID, dataModelID string) (*ChallengeResponse, error) {
	dm, err := s.GetDataModel(ctx, callerID, dataModelID)
	if err != nil {
		return nil, err
	}
	if dm.Status != models.StatusActive {
		return nil, fmt.Errorf("DataModel is already deleted: %w", models.ErrConflict)
	}
	if err := s.ensureNoPendingTransfer(ctx, dm.ID); err != nil {
		return nil, err
	}
	warning := fmt.Sprintf("Deleting DataModel %q (%s) will soft-delete all associated Payloads and DataInstances.", dm.Name, dm.ID)
	return s.issueChallenge(ctx, callerID, dm.ID, models.ConfirmOpDeleteDataModel, warning)
}

// ConfirmDeleteDataModel consumes the one-time confirmation token and soft-deletes the DataModel, Payloads, and DataInstances.
func (s *Service) ConfirmDeleteDataModel(ctx context.Context, callerID, dataModelID, confirmationToken string) error {
	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		dm, err := s.GetDataModel(txCtx, callerID, dataModelID)
		if err != nil {
			return err
		}
		if dm.Status != models.StatusActive {
			return fmt.Errorf("DataModel is already deleted: %w", models.ErrConflict)
		}
		if err := s.ensureNoPendingTransfer(txCtx, dm.ID); err != nil {
			return err
		}
		if err := s.consumeChallenge(txCtx, callerID, dm.ID, models.ConfirmOpDeleteDataModel, confirmationToken); err != nil {
			return err
		}
		now := s.nowFn().UTC()
		if err := s.dmStore.UpdateStatus(txCtx, dm.ID, models.StatusDeleted, &now, now); err != nil {
			return err
		}
		if err := s.payloadStore.UpdatePayloadsStatusByDataModel(txCtx, dm.ID, models.StatusActive, models.StatusDeleted, &now, now); err != nil {
			return err
		}
		if err := s.instanceStore.UpdateInstancesStatusByDataModel(txCtx, dm.ID, models.StatusActive, models.StatusDeleted, &now, now); err != nil {
			return err
		}
		return s.dmStore.CreateAuditEvent(txCtx, &models.AuditEvent{
			ID:         uuid.NewString(),
			ActorID:    callerID,
			EntityType: "data_model",
			EntityID:   dm.ID,
			Action:     "soft_deleted",
			Metadata:   map[string]any{"name": dm.Name},
			CreatedAt:  now,
		})
	})
}

// InitiateRestoreDataModel validates lifecycle conditions and issues a one-time restoration challenge.
func (s *Service) InitiateRestoreDataModel(ctx context.Context, callerID, dataModelID string) (*ChallengeResponse, error) {
	dm, err := s.GetDataModel(ctx, callerID, dataModelID)
	if err != nil {
		return nil, err
	}
	if dm.Status != models.StatusDeleted {
		return nil, fmt.Errorf("DataModel is not deleted: %w", models.ErrConflict)
	}
	warning := fmt.Sprintf("Restoring DataModel %q (%s) will restore all associated Payloads and DataInstances.", dm.Name, dm.ID)
	return s.issueChallenge(ctx, callerID, dm.ID, models.ConfirmOpRestoreDataModel, warning)
}

// ConfirmRestoreDataModel consumes the one-time confirmation token and restores the DataModel, Payloads, and DataInstances.
func (s *Service) ConfirmRestoreDataModel(ctx context.Context, callerID, dataModelID, confirmationToken string) error {
	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		dm, err := s.GetDataModel(txCtx, callerID, dataModelID)
		if err != nil {
			return err
		}
		if dm.Status != models.StatusDeleted {
			return fmt.Errorf("DataModel is not deleted: %w", models.ErrConflict)
		}
		if err := s.consumeChallenge(txCtx, callerID, dm.ID, models.ConfirmOpRestoreDataModel, confirmationToken); err != nil {
			return err
		}
		now := s.nowFn().UTC()
		if err := s.dmStore.UpdateStatus(txCtx, dm.ID, models.StatusActive, nil, now); err != nil {
			return err
		}
		if err := s.payloadStore.UpdatePayloadsStatusByDataModel(txCtx, dm.ID, models.StatusDeleted, models.StatusActive, nil, now); err != nil {
			return err
		}
		if err := s.instanceStore.UpdateInstancesStatusByDataModel(txCtx, dm.ID, models.StatusDeleted, models.StatusActive, nil, now); err != nil {
			return err
		}
		return s.dmStore.CreateAuditEvent(txCtx, &models.AuditEvent{
			ID:         uuid.NewString(),
			ActorID:    callerID,
			EntityType: "data_model",
			EntityID:   dm.ID,
			Action:     "restored",
			Metadata:   map[string]any{"name": dm.Name},
			CreatedAt:  now,
		})
	})
}

func (s *Service) ensureNoPendingTransfer(ctx context.Context, dataModelID string) error {
	tr, err := s.dmStore.FindPendingTransferByDataModel(ctx, dataModelID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil
		}
		return err
	}
	if tr.ExpiresAt.After(s.nowFn().UTC()) {
		return fmt.Errorf("DataModel cannot be deleted while an ownership transfer is pending: %w", models.ErrConflict)
	}
	return nil
}

func (s *Service) issueChallenge(ctx context.Context, callerID, dataModelID string, op models.ConfirmationOperation, warning string) (*ChallengeResponse, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("generate confirmation token: %w", err)
	}
	raw := "ub_confirm_" + base64.RawURLEncoding.EncodeToString(buf)
	now := s.nowFn().UTC()
	ch := &models.ConfirmationChallenge{
		ID:             uuid.NewString(),
		MerchantID:     callerID,
		DataModelID:    dataModelID,
		Operation:      op,
		TokenHash:      hashChallengeToken(raw),
		WarningMessage: warning,
		ExpiresAt:      now.Add(defaultChallengeTTL),
		CreatedAt:      now,
	}
	if err := s.dmStore.CreateChallenge(ctx, ch); err != nil {
		return nil, err
	}
	return &ChallengeResponse{
		DataModelID:       dataModelID,
		Operation:         op,
		WarningMessage:    warning,
		ConfirmationToken: raw,
		ExpiresAt:         ch.ExpiresAt,
	}, nil
}

func (s *Service) consumeChallenge(ctx context.Context, callerID, dataModelID string, op models.ConfirmationOperation, rawToken string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return fmt.Errorf("confirmation_token is required: %w", models.ErrValidation)
	}
	ch, err := s.dmStore.FindChallengeByTokenHash(ctx, hashChallengeToken(rawToken))
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return fmt.Errorf("invalid confirmation_token: %w", models.ErrForbidden)
		}
		return err
	}
	now := s.nowFn().UTC()
	if ch.MerchantID != callerID || ch.DataModelID != dataModelID || ch.Operation != op {
		return fmt.Errorf("confirmation_token does not match this operation or DataModel: %w", models.ErrForbidden)
	}
	if ch.ConsumedAt != nil {
		return fmt.Errorf("confirmation_token has already been used: %w", models.ErrConflict)
	}
	if !ch.ExpiresAt.After(now) {
		return fmt.Errorf("confirmation_token has expired: %w", models.ErrConflict)
	}
	return s.dmStore.MarkChallengeConsumed(ctx, ch.ID, now)
}

func hashChallengeToken(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func normalizePagination(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
