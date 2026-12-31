package data_model

import (
	"context"
	"time"

	"user-base/internal/models"
	"user-base/internal/storage/repositories"
)

type DataModelStore interface {
	repositories.BaseRepo[
		string,
		SaveDataModelDTO,
		DataModelFilter,
		*models.DataModel,
	]

	Create(ctx context.Context, dm *models.DataModel) error
	ListByOwner(ctx context.Context, ownerID string, includeDeleted bool, limit, offset int) ([]*models.DataModel, int, error)
	UpdateModel(ctx context.Context, dm *models.DataModel) error
	UpdatePayloadConfig(ctx context.Context, id string, cfg models.PayloadConfiguration, updatedAt time.Time) error
	UpdateOwner(ctx context.Context, id, newOwnerID string, updatedAt time.Time) error
	UpdateStatus(ctx context.Context, id string, status models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error

	CreateTransfer(ctx context.Context, tr *models.OwnershipTransfer) error
	FindTransferByID(ctx context.Context, id string) (*models.OwnershipTransfer, error)
	FindPendingTransferByDataModel(ctx context.Context, dataModelID string) (*models.OwnershipTransfer, error)
	ListTransfersForMerchant(ctx context.Context, merchantID string, limit, offset int) ([]*models.OwnershipTransfer, int, error)
	UpdateTransferStatus(ctx context.Context, id string, status models.OwnershipTransferStatus, resolvedAt *time.Time, updatedAt time.Time) error

	CreateOwnershipHistory(ctx context.Context, h *models.OwnershipHistory) error
	CloseActiveOwnershipHistory(ctx context.Context, dataModelID string, endedAt time.Time) error
	ListOwnershipHistory(ctx context.Context, dataModelID string) ([]*models.OwnershipHistory, error)

	CreateChallenge(ctx context.Context, ch *models.ConfirmationChallenge) error
	FindChallengeByTokenHash(ctx context.Context, tokenHash string) (*models.ConfirmationChallenge, error)
	MarkChallengeConsumed(ctx context.Context, id string, consumedAt time.Time) error

	CreateAuditEvent(ctx context.Context, ev *models.AuditEvent) error
}
