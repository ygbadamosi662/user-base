package payload

import (
	"context"
	"fmt"
	"time"

	"user-base/internal/models"
	"user-base/internal/storage"
	"user-base/internal/storage/repositories"
)

var _ PayloadStore = (*PayloadRepository)(nil)

type PayloadRepository struct {
	driver *storage.Driver
}

func NewPayloadRepository(driver *storage.Driver) (*PayloadRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &PayloadRepository{driver: driver}, nil
}

func (r *PayloadRepository) Save(ctx context.Context, dto SavePayloadDTO) (*models.Payload, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *PayloadRepository) FindByID(ctx context.Context, id string) (*models.Payload, error) {
	return r.FindPayloadByID(ctx, id)
}

func (r *PayloadRepository) FindByFilter(ctx context.Context, filter PayloadFilter) (*repositories.PaginationDTO[*models.Payload], error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByFilterPostgres(ctx, filter)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByFilter")
	}
}

func (r *PayloadRepository) Update(ctx context.Context, dto SavePayloadDTO) error {
	return r.UpdatePayload(ctx, &models.Payload{
		ID:          dto.ID,
		Name:        dto.Name,
		Description: dto.Description,
		UpdatedAt:   time.Now().UTC(),
	})
}

func (r *PayloadRepository) Delete(ctx context.Context, id string) error {
	now := time.Now().UTC()
	return r.SoftDeletePayload(ctx, id, now, now)
}

func (r *PayloadRepository) CreatePayload(ctx context.Context, p *models.Payload) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createPayloadPostgres(ctx, p)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreatePayload")
	}
}

func (r *PayloadRepository) FindPayloadByID(ctx context.Context, id string) (*models.Payload, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findPayloadByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindPayloadByID")
	}
}

func (r *PayloadRepository) ListPayloadsByDataModel(ctx context.Context, dataModelID string, includeDeleted bool) ([]*models.Payload, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listPayloadsByDataModelPostgres(ctx, dataModelID, includeDeleted)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListPayloadsByDataModel")
	}
}

func (r *PayloadRepository) UpdatePayload(ctx context.Context, p *models.Payload) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updatePayloadPostgres(ctx, p)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdatePayload")
	}
}

func (r *PayloadRepository) VersionPayload(ctx context.Context, payloadID string, version int, frozenAt, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.versionPayloadPostgres(ctx, payloadID, version, frozenAt, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "VersionPayload")
	}
}

func (r *PayloadRepository) NextPayloadVersion(ctx context.Context, dataModelID string) (int, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.nextPayloadVersionPostgres(ctx, dataModelID)
	default:
		return 0, storage.NewUnsupportedDriverError(r.driver.Active, "NextPayloadVersion")
	}
}

func (r *PayloadRepository) SoftDeletePayload(ctx context.Context, payloadID string, deletedAt, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.softDeletePayloadPostgres(ctx, payloadID, deletedAt, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "SoftDeletePayload")
	}
}

func (r *PayloadRepository) UpdatePayloadsStatusByDataModel(ctx context.Context, dataModelID string, fromStatus, toStatus models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updatePayloadsStatusByDataModelPostgres(ctx, dataModelID, fromStatus, toStatus, deletedAt, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdatePayloadsStatusByDataModel")
	}
}

func (r *PayloadRepository) CreateField(ctx context.Context, f *models.Field) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createFieldPostgres(ctx, f)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateField")
	}
}

func (r *PayloadRepository) FindFieldByID(ctx context.Context, id string) (*models.Field, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findFieldByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindFieldByID")
	}
}

func (r *PayloadRepository) ListFieldsByPayload(ctx context.Context, payloadID string) ([]*models.Field, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listFieldsByPayloadPostgres(ctx, payloadID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListFieldsByPayload")
	}
}

func (r *PayloadRepository) UpdateField(ctx context.Context, f *models.Field) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateFieldPostgres(ctx, f)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdateField")
	}
}

func (r *PayloadRepository) ReorderFields(ctx context.Context, payloadID string, fieldOrder map[string]int, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.reorderFieldsPostgres(ctx, payloadID, fieldOrder, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "ReorderFields")
	}
}

func (r *PayloadRepository) SoftDeleteField(ctx context.Context, fieldID string, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.softDeleteFieldPostgres(ctx, fieldID, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "SoftDeleteField")
	}
}

func (r *PayloadRepository) CreateTransitionMandate(ctx context.Context, m *models.TransitionMandate) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createTransitionMandatePostgres(ctx, m)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateTransitionMandate")
	}
}

func (r *PayloadRepository) FindTransitionMandateByID(ctx context.Context, id string) (*models.TransitionMandate, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findTransitionMandateByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindTransitionMandateByID")
	}
}

func (r *PayloadRepository) ListTransitionMandatesByPayload(ctx context.Context, payloadID string) ([]*models.TransitionMandate, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listTransitionMandatesByPayloadPostgres(ctx, payloadID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListTransitionMandatesByPayload")
	}
}

func (r *PayloadRepository) UpdateTransitionMandate(ctx context.Context, m *models.TransitionMandate) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateTransitionMandatePostgres(ctx, m)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdateTransitionMandate")
	}
}

func (r *PayloadRepository) DeleteTransitionMandate(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deleteTransitionMandatePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "DeleteTransitionMandate")
	}
}
