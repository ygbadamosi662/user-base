package merchant

import (
	"context"
	"time"

	"user-base/internal/models"
	"user-base/internal/storage/repositories"
)

type MerchantStore interface {
	repositories.BaseRepo[
		string,
		SaveMerchantDTO,
		MerchantFilter,
		*models.Merchant,
	]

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
