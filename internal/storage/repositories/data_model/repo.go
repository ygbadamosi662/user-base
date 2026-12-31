package data_model

import (
	"context"
	"fmt"
	"time"

	"user-base/internal/models"
	"user-base/internal/storage"
	"user-base/internal/storage/repositories"
)

var _ DataModelStore = (*DataModelRepository)(nil)

type DataModelRepository struct {
	driver *storage.Driver
}

func NewDataModelRepository(driver *storage.Driver) (*DataModelRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &DataModelRepository{driver: driver}, nil
}

func (r *DataModelRepository) Save(ctx context.Context, dto SaveDataModelDTO) (*models.DataModel, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *DataModelRepository) FindByID(ctx context.Context, id string) (*models.DataModel, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByID")
	}
}

func (r *DataModelRepository) FindByFilter(ctx context.Context, filter DataModelFilter) (*repositories.PaginationDTO[*models.DataModel], error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByFilterPostgres(ctx, filter)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByFilter")
	}
}

func (r *DataModelRepository) Update(ctx context.Context, dto SaveDataModelDTO) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateDTOPostgres(ctx, dto)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Update")
	}
}

func (r *DataModelRepository) Delete(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		now := time.Now().UTC()
		return r.updateStatusPostgres(ctx, id, models.StatusDeleted, &now, now)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Delete")
	}
}

func (r *DataModelRepository) Create(ctx context.Context, dm *models.DataModel) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createPostgres(ctx, dm)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Create")
	}
}

func (r *DataModelRepository) ListByOwner(ctx context.Context, ownerID string, includeDeleted bool, limit, offset int) ([]*models.DataModel, int, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listByOwnerPostgres(ctx, ownerID, includeDeleted, limit, offset)
	default:
		return nil, 0, storage.NewUnsupportedDriverError(r.driver.Active, "ListByOwner")
	}
}

func (r *DataModelRepository) UpdateModel(ctx context.Context, dm *models.DataModel) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateModelPostgres(ctx, dm)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdateModel")
	}
}

func (r *DataModelRepository) UpdatePayloadConfig(ctx context.Context, id string, cfg models.PayloadConfiguration, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updatePayloadConfigPostgres(ctx, id, cfg, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdatePayloadConfig")
	}
}

func (r *DataModelRepository) UpdateOwner(ctx context.Context, id, newOwnerID string, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateOwnerPostgres(ctx, id, newOwnerID, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdateOwner")
	}
}

func (r *DataModelRepository) UpdateStatus(ctx context.Context, id string, status models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateStatusPostgres(ctx, id, status, deletedAt, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdateStatus")
	}
}

func (r *DataModelRepository) CreateTransfer(ctx context.Context, tr *models.OwnershipTransfer) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createTransferPostgres(ctx, tr)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateTransfer")
	}
}

func (r *DataModelRepository) FindTransferByID(ctx context.Context, id string) (*models.OwnershipTransfer, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findTransferByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindTransferByID")
	}
}

func (r *DataModelRepository) FindPendingTransferByDataModel(ctx context.Context, dataModelID string) (*models.OwnershipTransfer, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findPendingTransferByDataModelPostgres(ctx, dataModelID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindPendingTransferByDataModel")
	}
}

func (r *DataModelRepository) ListTransfersForMerchant(ctx context.Context, merchantID string, limit, offset int) ([]*models.OwnershipTransfer, int, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listTransfersForMerchantPostgres(ctx, merchantID, limit, offset)
	default:
		return nil, 0, storage.NewUnsupportedDriverError(r.driver.Active, "ListTransfersForMerchant")
	}
}

func (r *DataModelRepository) UpdateTransferStatus(ctx context.Context, id string, status models.OwnershipTransferStatus, resolvedAt *time.Time, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateTransferStatusPostgres(ctx, id, status, resolvedAt, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdateTransferStatus")
	}
}

func (r *DataModelRepository) CreateOwnershipHistory(ctx context.Context, h *models.OwnershipHistory) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createOwnershipHistoryPostgres(ctx, h)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateOwnershipHistory")
	}
}

func (r *DataModelRepository) CloseActiveOwnershipHistory(ctx context.Context, dataModelID string, endedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.closeActiveOwnershipHistoryPostgres(ctx, dataModelID, endedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CloseActiveOwnershipHistory")
	}
}

func (r *DataModelRepository) ListOwnershipHistory(ctx context.Context, dataModelID string) ([]*models.OwnershipHistory, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listOwnershipHistoryPostgres(ctx, dataModelID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListOwnershipHistory")
	}
}

func (r *DataModelRepository) CreateChallenge(ctx context.Context, ch *models.ConfirmationChallenge) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createChallengePostgres(ctx, ch)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateChallenge")
	}
}

func (r *DataModelRepository) FindChallengeByTokenHash(ctx context.Context, tokenHash string) (*models.ConfirmationChallenge, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findChallengeByTokenHashPostgres(ctx, tokenHash)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindChallengeByTokenHash")
	}
}

func (r *DataModelRepository) MarkChallengeConsumed(ctx context.Context, id string, consumedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.markChallengeConsumedPostgres(ctx, id, consumedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "MarkChallengeConsumed")
	}
}

func (r *DataModelRepository) CreateAuditEvent(ctx context.Context, ev *models.AuditEvent) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createAuditEventPostgres(ctx, ev)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateAuditEvent")
	}
}
