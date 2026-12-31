package payload

import (
	"context"
	"time"

	"user-base/internal/models"
	"user-base/internal/storage/repositories"
)

type PayloadStore interface {
	repositories.BaseRepo[
		string,
		SavePayloadDTO,
		PayloadFilter,
		*models.Payload,
	]

	CreatePayload(ctx context.Context, p *models.Payload) error
	FindPayloadByID(ctx context.Context, id string) (*models.Payload, error)
	ListPayloadsByDataModel(ctx context.Context, dataModelID string, includeDeleted bool) ([]*models.Payload, error)
	UpdatePayload(ctx context.Context, p *models.Payload) error
	VersionPayload(ctx context.Context, payloadID string, version int, frozenAt, updatedAt time.Time) error
	NextPayloadVersion(ctx context.Context, dataModelID string) (int, error)
	SoftDeletePayload(ctx context.Context, payloadID string, deletedAt, updatedAt time.Time) error
	UpdatePayloadsStatusByDataModel(ctx context.Context, dataModelID string, fromStatus, toStatus models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error

	CreateField(ctx context.Context, f *models.Field) error
	FindFieldByID(ctx context.Context, id string) (*models.Field, error)
	ListFieldsByPayload(ctx context.Context, payloadID string) ([]*models.Field, error)
	UpdateField(ctx context.Context, f *models.Field) error
	ReorderFields(ctx context.Context, payloadID string, fieldOrder map[string]int, updatedAt time.Time) error
	SoftDeleteField(ctx context.Context, fieldID string, updatedAt time.Time) error

	CreateTransitionMandate(ctx context.Context, m *models.TransitionMandate) error
	FindTransitionMandateByID(ctx context.Context, id string) (*models.TransitionMandate, error)
	ListTransitionMandatesByPayload(ctx context.Context, payloadID string) ([]*models.TransitionMandate, error)
	UpdateTransitionMandate(ctx context.Context, m *models.TransitionMandate) error
	DeleteTransitionMandate(ctx context.Context, id string) error
}
