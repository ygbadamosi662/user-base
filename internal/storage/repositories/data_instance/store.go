package data_instance

import (
	"context"
	"time"

	"user-base/internal/models"
	"user-base/internal/storage/repositories"
)

type DataInstanceStore interface {
	repositories.BaseRepo[
		string,
		SaveDataInstanceDTO,
		DataInstanceFilter,
		*models.DataInstance,
	]

	CreateInstance(ctx context.Context, inst *models.DataInstance) error
	FindInstanceByID(ctx context.Context, id string) (*models.DataInstance, error)
	FindInstanceBySourceAndPayload(ctx context.Context, sourceInstanceID, payloadID string) (*models.DataInstance, error)
	ListInstancesByDataModel(ctx context.Context, dataModelID string, includeDeleted bool) ([]*models.DataInstance, error)
	UpdateInstance(ctx context.Context, inst *models.DataInstance) error
	UpdateInstancesStatusByDataModel(ctx context.Context, dataModelID string, fromStatus, toStatus models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error

	ReserveUniqueValue(ctx context.Context, res *models.UniqueValueReservation) error
	DeleteUniqueReservationsByInstanceAndField(ctx context.Context, instanceID, fieldID string) error

	CreateAppliedMandate(ctx context.Context, am *models.AppliedMandate) error
	ListAppliedMandatesByInstance(ctx context.Context, instanceID string) ([]*models.AppliedMandate, error)
}
