package repositories

import (
	"context"
	"time"

	"user-base/internal/models"
)

// TxManager executes a function atomically within a database transaction.
type TxManager interface {
	RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error
}

// MerchantStore persists merchant identities, TOTP credentials, recovery codes, and API tokens.
type MerchantStore interface {
	CreateMerchant(ctx context.Context, m *models.Merchant) error
	FindMerchantByID(ctx context.Context, id string) (*models.Merchant, error)
	FindMerchantByEmail(ctx context.Context, email string) (*models.Merchant, error)
	UpdateMerchantStatus(ctx context.Context, id string, status models.MerchantStatus, updatedAt time.Time) error

	UpsertTOTPCredential(ctx context.Context, cred *models.MerchantTOTPCredential) error
	FindTOTPCredential(ctx context.Context, merchantID string) (*models.MerchantTOTPCredential, error)

	ReplaceRecoveryCodes(ctx context.Context, merchantID string, codes []*models.MerchantRecoveryCode) error
	FindUnusedRecoveryCode(ctx context.Context, merchantID, codeHash string) (*models.MerchantRecoveryCode, error)
	MarkRecoveryCodeUsed(ctx context.Context, id string, usedAt time.Time) error

	CreateAuthToken(ctx context.Context, token *models.AuthToken) error
	FindAuthTokenByHash(ctx context.Context, tokenHash string) (*models.AuthToken, error)
	ListAuthTokensByMerchant(ctx context.Context, merchantID string) ([]*models.AuthToken, error)
	RevokeAuthToken(ctx context.Context, tokenID, merchantID string, revokedAt time.Time) error
	RevokeAllAuthTokens(ctx context.Context, merchantID string, revokedAt time.Time) error
}

// DataModelStore persists DataModels, ownership transfers, history, confirmation challenges, and audit events.
type DataModelStore interface {
	Create(ctx context.Context, dm *models.DataModel) error
	FindByID(ctx context.Context, id string) (*models.DataModel, error)
	ListByOwner(ctx context.Context, ownerID string, includeDeleted bool, limit, offset int) ([]*models.DataModel, int, error)
	Update(ctx context.Context, dm *models.DataModel) error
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

// PayloadStore persists Payloads and their Fields.
type PayloadStore interface {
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

// DataInstanceStore persists DataInstances, applied mandates, and concurrency-safe unique value reservations.
type DataInstanceStore interface {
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
