package merchant

import (
	"context"
	"fmt"
	"time"

	"user-base/internal/models"
	"user-base/internal/storage"
	"user-base/internal/storage/repositories"
)

var _ MerchantStore = (*MerchantRepository)(nil)

type MerchantRepository struct {
	driver *storage.Driver
}

func NewMerchantRepository(driver *storage.Driver) (*MerchantRepository, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required")
	}
	return &MerchantRepository{driver: driver}, nil
}

func (r *MerchantRepository) Save(ctx context.Context, dto SaveMerchantDTO) (*models.Merchant, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.savePostgres(ctx, dto)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "Save")
	}
}

func (r *MerchantRepository) FindByID(ctx context.Context, id string) (*models.Merchant, error) {
	return r.FindMerchantByID(ctx, id)
}

func (r *MerchantRepository) FindByFilter(ctx context.Context, filter MerchantFilter) (*repositories.PaginationDTO[*models.Merchant], error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findByFilterPostgres(ctx, filter)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindByFilter")
	}
}

func (r *MerchantRepository) Update(ctx context.Context, dto SaveMerchantDTO) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updatePostgres(ctx, dto)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Update")
	}
}

func (r *MerchantRepository) Delete(ctx context.Context, id string) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.deletePostgres(ctx, id)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "Delete")
	}
}

func (r *MerchantRepository) CreateMerchant(ctx context.Context, m *models.Merchant) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createMerchantPostgres(ctx, m)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateMerchant")
	}
}

func (r *MerchantRepository) FindMerchantByID(ctx context.Context, id string) (*models.Merchant, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findMerchantByIDPostgres(ctx, id)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindMerchantByID")
	}
}

func (r *MerchantRepository) FindMerchantByEmail(ctx context.Context, email string) (*models.Merchant, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findMerchantByEmailPostgres(ctx, email)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindMerchantByEmail")
	}
}

func (r *MerchantRepository) UpdateMerchantStatus(ctx context.Context, id string, status models.MerchantStatus, updatedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.updateMerchantStatusPostgres(ctx, id, status, updatedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpdateMerchantStatus")
	}
}

func (r *MerchantRepository) UpsertTOTPCredential(ctx context.Context, cred *models.MerchantTOTPCredential) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.upsertTOTPCredentialPostgres(ctx, cred)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "UpsertTOTPCredential")
	}
}

func (r *MerchantRepository) FindTOTPCredential(ctx context.Context, merchantID string) (*models.MerchantTOTPCredential, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findTOTPCredentialPostgres(ctx, merchantID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindTOTPCredential")
	}
}

func (r *MerchantRepository) ReplaceRecoveryCodes(ctx context.Context, merchantID string, codes []*models.MerchantRecoveryCode) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.replaceRecoveryCodesPostgres(ctx, merchantID, codes)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "ReplaceRecoveryCodes")
	}
}

func (r *MerchantRepository) FindUnusedRecoveryCode(ctx context.Context, merchantID, codeHash string) (*models.MerchantRecoveryCode, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findUnusedRecoveryCodePostgres(ctx, merchantID, codeHash)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindUnusedRecoveryCode")
	}
}

func (r *MerchantRepository) MarkRecoveryCodeUsed(ctx context.Context, id string, usedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.markRecoveryCodeUsedPostgres(ctx, id, usedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "MarkRecoveryCodeUsed")
	}
}

func (r *MerchantRepository) CreateAuthToken(ctx context.Context, token *models.AuthToken) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.createAuthTokenPostgres(ctx, token)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "CreateAuthToken")
	}
}

func (r *MerchantRepository) FindAuthTokenByHash(ctx context.Context, tokenHash string) (*models.AuthToken, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.findAuthTokenByHashPostgres(ctx, tokenHash)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "FindAuthTokenByHash")
	}
}

func (r *MerchantRepository) ListAuthTokensByMerchant(ctx context.Context, merchantID string) ([]*models.AuthToken, error) {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.listAuthTokensByMerchantPostgres(ctx, merchantID)
	default:
		return nil, storage.NewUnsupportedDriverError(r.driver.Active, "ListAuthTokensByMerchant")
	}
}

func (r *MerchantRepository) RevokeAuthToken(ctx context.Context, tokenID, merchantID string, revokedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.revokeAuthTokenPostgres(ctx, tokenID, merchantID, revokedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "RevokeAuthToken")
	}
}

func (r *MerchantRepository) RevokeAllAuthTokens(ctx context.Context, merchantID string, revokedAt time.Time) error {
	switch r.driver.Active {
	case storage.DriverPostgres:
		return r.revokeAllAuthTokensPostgres(ctx, merchantID, revokedAt)
	default:
		return storage.NewUnsupportedDriverError(r.driver.Active, "RevokeAllAuthTokens")
	}
}
