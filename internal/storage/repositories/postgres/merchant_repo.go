package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"user-base/internal/models"
	"user-base/internal/storage/dbs"
)

// MerchantRepository implements repositories.MerchantStore in PostgreSQL.
type MerchantRepository struct {
	pool *pgxpool.Pool
}

// NewMerchantRepository creates a new MerchantRepository.
func NewMerchantRepository(pool *pgxpool.Pool) *MerchantRepository {
	return &MerchantRepository{pool: pool}
}

func (r *MerchantRepository) CreateMerchant(ctx context.Context, m *models.Merchant) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("create merchant querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO merchants (id, name, email, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, m.ID, m.Name, m.Email, string(m.Status), m.CreatedAt, m.UpdatedAt)
	return mapPGError("create merchant", err)
}

func (r *MerchantRepository) FindMerchantByID(ctx context.Context, id string) (*models.Merchant, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("find merchant by id querier: %w", err)
	}
	var m models.Merchant
	var status string
	err = q.QueryRow(ctx, `
		SELECT id, name, email, status, created_at, updated_at
		FROM merchants WHERE id = $1
	`, id).Scan(&m.ID, &m.Name, &m.Email, &status, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return nil, mapPGError("find merchant by id", err)
	}
	m.Status = models.MerchantStatus(status)
	return &m, nil
}

func (r *MerchantRepository) FindMerchantByEmail(ctx context.Context, email string) (*models.Merchant, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("find merchant by email querier: %w", err)
	}
	var m models.Merchant
	var status string
	err = q.QueryRow(ctx, `
		SELECT id, name, email, status, created_at, updated_at
		FROM merchants WHERE LOWER(email) = LOWER($1)
	`, email).Scan(&m.ID, &m.Name, &m.Email, &status, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return nil, mapPGError("find merchant by email", err)
	}
	m.Status = models.MerchantStatus(status)
	return &m, nil
}

func (r *MerchantRepository) UpdateMerchantStatus(ctx context.Context, id string, status models.MerchantStatus, updatedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("update merchant status querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE merchants SET status = $2, updated_at = $3 WHERE id = $1
	`, id, string(status), updatedAt)
	if err != nil {
		return mapPGError("update merchant status", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update merchant status: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MerchantRepository) UpsertTOTPCredential(ctx context.Context, cred *models.MerchantTOTPCredential) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("upsert totp credential querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO merchant_totp_credentials (
			merchant_id, encrypted_secret, nonce, enrolled, last_used_step, failed_attempts, locked_until, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (merchant_id) DO UPDATE SET
			encrypted_secret = EXCLUDED.encrypted_secret,
			nonce = EXCLUDED.nonce,
			enrolled = EXCLUDED.enrolled,
			last_used_step = EXCLUDED.last_used_step,
			failed_attempts = EXCLUDED.failed_attempts,
			locked_until = EXCLUDED.locked_until,
			updated_at = EXCLUDED.updated_at
	`, cred.MerchantID, cred.EncryptedSecret, cred.Nonce, cred.Enrolled, cred.LastUsedStep, cred.FailedAttempts, cred.LockedUntil, cred.CreatedAt, cred.UpdatedAt)
	return mapPGError("upsert totp credential", err)
}

func (r *MerchantRepository) FindTOTPCredential(ctx context.Context, merchantID string) (*models.MerchantTOTPCredential, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("find totp credential querier: %w", err)
	}
	var c models.MerchantTOTPCredential
	err = q.QueryRow(ctx, `
		SELECT merchant_id, encrypted_secret, nonce, enrolled, last_used_step, failed_attempts, locked_until, created_at, updated_at
		FROM merchant_totp_credentials WHERE merchant_id = $1
	`, merchantID).Scan(&c.MerchantID, &c.EncryptedSecret, &c.Nonce, &c.Enrolled, &c.LastUsedStep, &c.FailedAttempts, &c.LockedUntil, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, mapPGError("find totp credential", err)
	}
	return &c, nil
}

func (r *MerchantRepository) ReplaceRecoveryCodes(ctx context.Context, merchantID string, codes []*models.MerchantRecoveryCode) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("replace recovery codes querier: %w", err)
	}
	if _, err := q.Exec(ctx, `DELETE FROM merchant_recovery_codes WHERE merchant_id = $1`, merchantID); err != nil {
		return mapPGError("delete old recovery codes", err)
	}
	for _, c := range codes {
		if _, err := q.Exec(ctx, `
			INSERT INTO merchant_recovery_codes (id, merchant_id, code_hash, used_at, created_at)
			VALUES ($1, $2, $3, $4, $5)
		`, c.ID, c.MerchantID, c.CodeHash, c.UsedAt, c.CreatedAt); err != nil {
			return mapPGError("insert recovery code", err)
		}
	}
	return nil
}

func (r *MerchantRepository) FindUnusedRecoveryCode(ctx context.Context, merchantID, codeHash string) (*models.MerchantRecoveryCode, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("find unused recovery code querier: %w", err)
	}
	var c models.MerchantRecoveryCode
	err = q.QueryRow(ctx, `
		SELECT id, merchant_id, code_hash, used_at, created_at
		FROM merchant_recovery_codes
		WHERE merchant_id = $1 AND code_hash = $2 AND used_at IS NULL
	`, merchantID, codeHash).Scan(&c.ID, &c.MerchantID, &c.CodeHash, &c.UsedAt, &c.CreatedAt)
	if err != nil {
		return nil, mapPGError("find unused recovery code", err)
	}
	return &c, nil
}

func (r *MerchantRepository) MarkRecoveryCodeUsed(ctx context.Context, id string, usedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("mark recovery code used querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE merchant_recovery_codes SET used_at = $2 WHERE id = $1 AND used_at IS NULL
	`, id, usedAt)
	if err != nil {
		return mapPGError("mark recovery code used", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("mark recovery code used: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MerchantRepository) CreateAuthToken(ctx context.Context, token *models.AuthToken) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("create auth token querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO auth_tokens (id, merchant_id, token_hash, label, expires_at, revoked_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, token.ID, token.MerchantID, token.TokenHash, token.Label, token.ExpiresAt, token.RevokedAt, token.CreatedAt)
	return mapPGError("create auth token", err)
}

func (r *MerchantRepository) FindAuthTokenByHash(ctx context.Context, tokenHash string) (*models.AuthToken, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("find auth token querier: %w", err)
	}
	var t models.AuthToken
	err = q.QueryRow(ctx, `
		SELECT id, merchant_id, token_hash, label, expires_at, revoked_at, created_at
		FROM auth_tokens WHERE token_hash = $1
	`, tokenHash).Scan(&t.ID, &t.MerchantID, &t.TokenHash, &t.Label, &t.ExpiresAt, &t.RevokedAt, &t.CreatedAt)
	if err != nil {
		return nil, mapPGError("find auth token", err)
	}
	return &t, nil
}

func (r *MerchantRepository) ListAuthTokensByMerchant(ctx context.Context, merchantID string) ([]*models.AuthToken, error) {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return nil, fmt.Errorf("list auth tokens querier: %w", err)
	}
	rows, err := q.Query(ctx, `
		SELECT id, merchant_id, token_hash, label, expires_at, revoked_at, created_at
		FROM auth_tokens WHERE merchant_id = $1 ORDER BY created_at DESC
	`, merchantID)
	if err != nil {
		return nil, mapPGError("list auth tokens", err)
	}
	defer rows.Close()

	var tokens []*models.AuthToken
	for rows.Next() {
		var t models.AuthToken
		if err := rows.Scan(&t.ID, &t.MerchantID, &t.TokenHash, &t.Label, &t.ExpiresAt, &t.RevokedAt, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan auth token: %w", err)
		}
		tokens = append(tokens, &t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate auth tokens: %w", err)
	}
	return tokens, nil
}

func (r *MerchantRepository) RevokeAuthToken(ctx context.Context, tokenID, merchantID string, revokedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("revoke auth token querier: %w", err)
	}
	tag, err := q.Exec(ctx, `
		UPDATE auth_tokens SET revoked_at = $3
		WHERE id = $1 AND merchant_id = $2 AND revoked_at IS NULL
	`, tokenID, merchantID, revokedAt)
	if err != nil {
		return mapPGError("revoke auth token", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("revoke auth token: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MerchantRepository) RevokeAllAuthTokens(ctx context.Context, merchantID string, revokedAt time.Time) error {
	q, err := dbs.GetQuerier(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("revoke all auth tokens querier: %w", err)
	}
	_, err = q.Exec(ctx, `
		UPDATE auth_tokens SET revoked_at = $2
		WHERE merchant_id = $1 AND revoked_at IS NULL
	`, merchantID, revokedAt)
	return mapPGError("revoke all auth tokens", err)
}
