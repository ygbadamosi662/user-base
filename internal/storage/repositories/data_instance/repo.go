package data_instance

import (
	"context"
	"fmt"
	"time"

	"user-base/internal/models"
	"user-base/internal/storage"
	"user-base/internal/storage/repositories"
)

var _ DataInstanceStore = (*DataInstanceRepository)(nil)

type DataInstanceRepository struct {
	driver *storage.Driver
}

func NewDataInstanceRepository(driver *storage.Driver) (*DataInstanceRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &DataInstanceRepository{driver: driver}, nil
}

func (r *DataInstanceRepository) Save(ctx context.Context, dto SaveDataInstanceDTO) (*models.DataInstance, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *DataInstanceRepository) FindByID(ctx context.Context, id string) (*models.DataInstance, error) {
	return r.FindInstanceByID(ctx, id)
}

func (r *DataInstanceRepository) FindByFilter(ctx context.Context, filter DataInstanceFilter) (*repositories.PaginationDTO[*models.DataInstance], error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByFilterPostgres(ctx, filter)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByFilter")
	}
}

func (r *DataInstanceRepository) Update(ctx context.Context, dto SaveDataInstanceDTO) error {
	return r.UpdateInstance(ctx, &models.DataInstance{
		ID:        dto.ID,
		Data:      dto.Data,
		Status:    dto.Status,
		UpdatedAt: time.Now().UTC(),
	})
}

func (r *DataInstanceRepository) Delete(ctx context.Context, id string) error {
	now := time.Now().UTC()
	inst, err := r.FindInstanceByID(ctx, id)
	if err != nil {
		return err
	}
	inst.Status = models.StatusDeleted
	inst.DeletedAt = &now
	inst.UpdatedAt = now
	return r.UpdateInstance(ctx, inst)
}

func (r *DataInstanceRepository) CreateInstance(ctx context.Context, inst *models.DataInstance) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createInstancePostgres(ctx, inst)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateInstance")
	}
}

func (r *DataInstanceRepository) FindInstanceByID(ctx context.Context, id string) (*models.DataInstance, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findInstanceByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindInstanceByID")
	}
}

func (r *DataInstanceRepository) FindInstanceBySourceAndPayload(ctx context.Context, sourceInstanceID, payloadID string) (*models.DataInstance, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findInstanceBySourceAndPayloadPostgres(ctx, sourceInstanceID, payloadID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindInstanceBySourceAndPayload")
	}
}

func (r *DataInstanceRepository) ListInstancesByDataModel(ctx context.Context, dataModelID string, includeDeleted bool) ([]*models.DataInstance, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listInstancesByDataModelPostgres(ctx, dataModelID, includeDeleted)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListInstancesByDataModel")
	}
}

func (r *DataInstanceRepository) UpdateInstance(ctx context.Context, inst *models.DataInstance) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateInstancePostgres(ctx, inst)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdateInstance")
	}
}

func (r *DataInstanceRepository) UpdateInstancesStatusByDataModel(ctx context.Context, dataModelID string, fromStatus, toStatus models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateInstancesStatusByDataModelPostgres(ctx, dataModelID, fromStatus, toStatus, deletedAt, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdateInstancesStatusByDataModel")
	}
}

func (r *DataInstanceRepository) ReserveUniqueValue(ctx context.Context, res *models.UniqueValueReservation) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.reserveUniqueValuePostgres(ctx, res)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "ReserveUniqueValue")
	}
}

func (r *DataInstanceRepository) DeleteUniqueReservationsByInstanceAndField(ctx context.Context, instanceID, fieldID string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deleteUniqueReservationsByInstanceAndFieldPostgres(ctx, instanceID, fieldID)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "DeleteUniqueReservationsByInstanceAndField")
	}
}

func (r *DataInstanceRepository) CreateAppliedMandate(ctx context.Context, am *models.AppliedMandate) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createAppliedMandatePostgres(ctx, am)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateAppliedMandate")
	}
}

func (r *DataInstanceRepository) ListAppliedMandatesByInstance(ctx context.Context, instanceID string) ([]*models.AppliedMandate, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listAppliedMandatesByInstancePostgres(ctx, instanceID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListAppliedMandatesByInstance")
	}
}
