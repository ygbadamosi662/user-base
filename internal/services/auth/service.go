package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"user-base/internal/models"
	"user-base/internal/storage/repositories"
	merchantRepo "user-base/internal/storage/repositories/merchant"
)

const (
	maxFailedTOTPAttempts = 5
	totpLockoutDuration   = 5 * time.Minute
	recoveryCodeCount     = 8
)

// Service manages merchant identities, Google Authenticator TOTP enrollment,
// recovery codes, and API access tokens.
type Service struct {
	store    merchantRepo.MerchantStore
	txMgr    repositories.TxManager
	encKey   []byte
	tokenTTL time.Duration
	nowFn    func() time.Time
}

// NewService creates a new auth Service.
func NewService(store merchantRepo.MerchantStore, txMgr repositories.TxManager, totpEncKey []byte, tokenTTL time.Duration) *Service {
	if tokenTTL <= 0 {
		tokenTTL = 720 * time.Hour
	}
	return &Service{
		store:    store,
		txMgr:    txMgr,
		encKey:   totpEncKey,
		tokenTTL: tokenTTL,
		nowFn:    time.Now,
	}
}

// RegisterRequest holds inputs for merchant registration.
type RegisterRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// RegisterResult returns the newly created merchant and TOTP QR enrollment details.
type RegisterResult struct {
	Merchant      *models.Merchant `json:"merchant"`
	OTPAuthURI    string           `json:"otpauth_uri"`
	QRCodeDataURL string           `json:"qr_code_data_url"`
	ManualSecret  string           `json:"manual_secret"`
}

// RegisterMerchant creates a merchant identity in pending_enrollment status and provisions a TOTP secret + QR code.
func (s *Service) RegisterMerchant(ctx context.Context, req RegisterRequest) (*RegisterResult, error) {
	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	verrs := &models.ValidationErrors{}
	if name == "" {
		verrs.Add("name", "required", "name is required")
	}
	if email == "" || !strings.Contains(email, "@") {
		verrs.Add("email", "invalid_email", "a valid email is required")
	}
	if verrs.HasErrors() {
		return nil, verrs
	}

	if existing, err := s.store.FindMerchantByEmail(ctx, email); err == nil && existing != nil {
		return nil, fmt.Errorf("merchant email %s already registered: %w", email, models.ErrConflict)
	} else if err != nil && !errors.Is(err, models.ErrNotFound) {
		return nil, fmt.Errorf("check existing merchant email: %w", err)
	}

	secret, err := generateTOTPSecret()
	if err != nil {
		return nil, err
	}
	encSecret, nonce, err := encryptSecret(s.encKey, secret)
	if err != nil {
		return nil, err
	}

	now := s.nowFn().UTC()
	merchant := &models.Merchant{
		ID:        uuid.NewString(),
		Name:      name,
		Email:     email,
		Status:    models.MerchantStatusPendingEnrollment,
		CreatedAt: now,
		UpdatedAt: now,
	}
	cred := &models.MerchantTOTPCredential{
		MerchantID:      merchant.ID,
		EncryptedSecret: encSecret,
		Nonce:           nonce,
		Enrolled:        false,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.CreateMerchant(txCtx, merchant); err != nil {
			return err
		}
		return s.store.UpsertTOTPCredential(txCtx, cred)
	}); err != nil {
		return nil, fmt.Errorf("register merchant: %w", err)
	}

	uri := buildOTPAuthURI(merchant.Email, secret)
	qrDataURL, err := generateQRCodeDataURL(uri)
	if err != nil {
		return nil, err
	}

	return &RegisterResult{
		Merchant:      merchant,
		OTPAuthURI:    uri,
		QRCodeDataURL: qrDataURL,
		ManualSecret:  secret,
	}, nil
}

// VerifyEnrollmentRequest verifies the first TOTP code to complete enrollment.
type VerifyEnrollmentRequest struct {
	MerchantID string `json:"merchant_id"`
	TOTPCode   string `json:"totp_code"`
	Label      string `json:"label,omitempty"`
}

// TokenProvisionResult returns a newly minted API token (shown once) and optional recovery codes.
type TokenProvisionResult struct {
	Token         *models.AuthToken `json:"token"`
	AccessToken   string            `json:"access_token"`
	RecoveryCodes []string          `json:"recovery_codes,omitempty"`
}

// VerifyTOTPEnrollment verifies the first TOTP code, activates the merchant,
// issues one-time recovery codes, and provisions the initial API access token.
func (s *Service) VerifyTOTPEnrollment(ctx context.Context, req VerifyEnrollmentRequest) (*TokenProvisionResult, error) {
	merchantID := strings.TrimSpace(req.MerchantID)
	if merchantID == "" || strings.TrimSpace(req.TOTPCode) == "" {
		return nil, fmt.Errorf("merchant_id and totp_code are required: %w", models.ErrValidation)
	}

	m, err := s.store.FindMerchantByID(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	cred, err := s.store.FindTOTPCredential(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	if cred.Enrolled {
		return nil, fmt.Errorf("merchant already enrolled: %w", models.ErrConflict)
	}
	if err := s.verifyAndAdvanceTOTP(ctx, cred, req.TOTPCode); err != nil {
		return nil, err
	}

	var result *TokenProvisionResult
	if err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		now := s.nowFn().UTC()
		cred.Enrolled = true
		cred.UpdatedAt = now
		if err := s.store.UpsertTOTPCredential(txCtx, cred); err != nil {
			return err
		}
		if m.Status == models.MerchantStatusPendingEnrollment {
			if err := s.store.UpdateMerchantStatus(txCtx, m.ID, models.MerchantStatusActive, now); err != nil {
				return err
			}
		}

		rawCodes, codeRecords, err := s.buildRecoveryCodes(m.ID, now)
		if err != nil {
			return err
		}
		if err := s.store.ReplaceRecoveryCodes(txCtx, m.ID, codeRecords); err != nil {
			return err
		}

		label := strings.TrimSpace(req.Label)
		if label == "" {
			label = "initial-token"
		}
		rawToken, tokenRec, err := s.buildAccessToken(m.ID, label, now)
		if err != nil {
			return err
		}
		if err := s.store.CreateAuthToken(txCtx, tokenRec); err != nil {
			return err
		}

		result = &TokenProvisionResult{
			Token:         tokenRec,
			AccessToken:   rawToken,
			RecoveryCodes: rawCodes,
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return result, nil
}

// ValidateAccessToken validates a raw API token (from Bearer header or request body) and resolves the active Merchant.
func (s *Service) ValidateAccessToken(ctx context.Context, rawToken string) (*models.Merchant, *models.AuthToken, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, nil, fmt.Errorf("missing access token: %w", models.ErrUnauthorized)
	}
	tokenHash := HashValue(rawToken)
	tok, err := s.store.FindAuthTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, nil, fmt.Errorf("invalid access token: %w", models.ErrUnauthorized)
		}
		return nil, nil, fmt.Errorf("lookup access token: %w", err)
	}
	now := s.nowFn().UTC()
	if tok.RevokedAt != nil {
		return nil, nil, fmt.Errorf("access token has been revoked: %w", models.ErrUnauthorized)
	}
	if !tok.ExpiresAt.After(now) {
		return nil, nil, fmt.Errorf("access token has expired: %w", models.ErrUnauthorized)
	}

	m, err := s.store.FindMerchantByID(ctx, tok.MerchantID)
	if err != nil {
		return nil, nil, fmt.Errorf("lookup token merchant: %w", err)
	}
	if m.Status != models.MerchantStatusActive {
		return nil, nil, fmt.Errorf("merchant account is not active: %w", models.ErrForbidden)
	}
	return m, tok, nil
}

// SensitiveTokenRequest represents a TOTP-gated token operation.
type SensitiveTokenRequest struct {
	MerchantID string `json:"merchant_id"`
	TOTPCode   string `json:"totp_code"`
	TokenID    string `json:"token_id,omitempty"`
	Label      string `json:"label,omitempty"`
}

// RotateAccessToken requires TOTP verification, revokes the specified token (or issues a new one), and returns a fresh token.
func (s *Service) RotateAccessToken(ctx context.Context, req SensitiveTokenRequest) (*TokenProvisionResult, error) {
	if err := s.requireVerifiedTOTP(ctx, req.MerchantID, req.TOTPCode); err != nil {
		return nil, err
	}
	var res *TokenProvisionResult
	if err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		now := s.nowFn().UTC()
		if strings.TrimSpace(req.TokenID) != "" {
			if err := s.store.RevokeAuthToken(txCtx, strings.TrimSpace(req.TokenID), req.MerchantID, now); err != nil {
				return err
			}
		}
		label := strings.TrimSpace(req.Label)
		if label == "" {
			label = "rotated-token"
		}
		rawToken, tok, err := s.buildAccessToken(req.MerchantID, label, now)
		if err != nil {
			return err
		}
		if err := s.store.CreateAuthToken(txCtx, tok); err != nil {
			return err
		}
		res = &TokenProvisionResult{Token: tok, AccessToken: rawToken}
		return nil
	}); err != nil {
		return nil, err
	}
	return res, nil
}

// ReplaceAccessToken requires TOTP verification, revokes ALL existing tokens for the merchant, and issues a new token.
func (s *Service) ReplaceAccessToken(ctx context.Context, req SensitiveTokenRequest) (*TokenProvisionResult, error) {
	if err := s.requireVerifiedTOTP(ctx, req.MerchantID, req.TOTPCode); err != nil {
		return nil, err
	}
	var res *TokenProvisionResult
	if err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		now := s.nowFn().UTC()
		if err := s.store.RevokeAllAuthTokens(txCtx, req.MerchantID, now); err != nil {
			return err
		}
		label := strings.TrimSpace(req.Label)
		if label == "" {
			label = "replacement-token"
		}
		rawToken, tok, err := s.buildAccessToken(req.MerchantID, label, now)
		if err != nil {
			return err
		}
		if err := s.store.CreateAuthToken(txCtx, tok); err != nil {
			return err
		}
		res = &TokenProvisionResult{Token: tok, AccessToken: rawToken}
		return nil
	}); err != nil {
		return nil, err
	}
	return res, nil
}

// RevokeAccessToken requires TOTP verification and revokes the specified token (or all tokens if TokenID is empty).
func (s *Service) RevokeAccessToken(ctx context.Context, req SensitiveTokenRequest) error {
	if err := s.requireVerifiedTOTP(ctx, req.MerchantID, req.TOTPCode); err != nil {
		return err
	}
	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		now := s.nowFn().UTC()
		if strings.TrimSpace(req.TokenID) != "" {
			return s.store.RevokeAuthToken(txCtx, strings.TrimSpace(req.TokenID), req.MerchantID, now)
		}
		return s.store.RevokeAllAuthTokens(txCtx, req.MerchantID, now)
	})
}

// RecoverAuthenticatorRequest uses a one-time recovery code to reset TOTP enrollment.
type RecoverAuthenticatorRequest struct {
	MerchantID   string `json:"merchant_id"`
	RecoveryCode string `json:"recovery_code"`
}

// RecoverAuthenticator consumes a one-time recovery code, revokes all active tokens,
// and generates a new TOTP secret + QR code requiring re-enrollment verification.
func (s *Service) RecoverAuthenticator(ctx context.Context, req RecoverAuthenticatorRequest) (*RegisterResult, error) {
	merchantID := strings.TrimSpace(req.MerchantID)
	rawCode := strings.TrimSpace(req.RecoveryCode)
	if merchantID == "" || rawCode == "" {
		return nil, fmt.Errorf("merchant_id and recovery_code are required: %w", models.ErrValidation)
	}

	var out *RegisterResult
	if err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		m, err := s.store.FindMerchantByID(txCtx, merchantID)
		if err != nil {
			return err
		}
		rc, err := s.store.FindUnusedRecoveryCode(txCtx, merchantID, HashValue(rawCode))
		if err != nil {
			if errors.Is(err, models.ErrNotFound) {
				return fmt.Errorf("invalid or already used recovery code: %w", models.ErrUnauthorized)
			}
			return err
		}

		now := s.nowFn().UTC()
		if err := s.store.MarkRecoveryCodeUsed(txCtx, rc.ID, now); err != nil {
			return err
		}
		if err := s.store.RevokeAllAuthTokens(txCtx, merchantID, now); err != nil {
			return err
		}

		secret, err := generateTOTPSecret()
		if err != nil {
			return err
		}
		encSecret, nonce, err := encryptSecret(s.encKey, secret)
		if err != nil {
			return err
		}
		cred := &models.MerchantTOTPCredential{
			MerchantID:      merchantID,
			EncryptedSecret: encSecret,
			Nonce:           nonce,
			Enrolled:        false,
			LastUsedStep:    0,
			FailedAttempts:  0,
			LockedUntil:     nil,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := s.store.UpsertTOTPCredential(txCtx, cred); err != nil {
			return err
		}

		uri := buildOTPAuthURI(m.Email, secret)
		qrDataURL, err := generateQRCodeDataURL(uri)
		if err != nil {
			return err
		}
		out = &RegisterResult{
			Merchant:      m,
			OTPAuthURI:    uri,
			QRCodeDataURL: qrDataURL,
			ManualSecret:  secret,
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) requireVerifiedTOTP(ctx context.Context, merchantID, code string) error {
	merchantID = strings.TrimSpace(merchantID)
	if merchantID == "" || strings.TrimSpace(code) == "" {
		return fmt.Errorf("merchant_id and totp_code are required: %w", models.ErrUnauthorized)
	}
	m, err := s.store.FindMerchantByID(ctx, merchantID)
	if err != nil {
		return err
	}
	if m.Status != models.MerchantStatusActive {
		return fmt.Errorf("merchant account is not active: %w", models.ErrForbidden)
	}
	cred, err := s.store.FindTOTPCredential(ctx, merchantID)
	if err != nil {
		return err
	}
	if !cred.Enrolled {
		return fmt.Errorf("google authenticator enrollment not completed: %w", models.ErrForbidden)
	}
	if err := s.verifyAndAdvanceTOTP(ctx, cred, code); err != nil {
		return err
	}
	return s.store.UpsertTOTPCredential(ctx, cred)
}

func (s *Service) verifyAndAdvanceTOTP(ctx context.Context, cred *models.MerchantTOTPCredential, code string) error {
	now := s.nowFn().UTC()
	if cred.LockedUntil != nil && cred.LockedUntil.After(now) {
		return fmt.Errorf("totp verification temporarily locked due to failed attempts: %w", models.ErrRateLimited)
	}

	secret, err := decryptSecret(s.encKey, cred.EncryptedSecret, cred.Nonce)
	if err != nil {
		return err
	}

	step, ok, err := VerifyTOTPCode(secret, code, now)
	if err != nil {
		return err
	}
	if !ok || step <= cred.LastUsedStep {
		cred.FailedAttempts++
		if cred.FailedAttempts >= maxFailedTOTPAttempts {
			until := now.Add(totpLockoutDuration)
			cred.LockedUntil = &until
		}
		cred.UpdatedAt = now
		if saveErr := s.store.UpsertTOTPCredential(ctx, cred); saveErr != nil {
			return fmt.Errorf("totp invalid (%w); failed to record attempt: %v", models.ErrUnauthorized, saveErr)
		}
		if !ok {
			return fmt.Errorf("invalid totp code: %w", models.ErrUnauthorized)
		}
		return fmt.Errorf("totp code already used (replay rejected): %w", models.ErrUnauthorized)
	}

	cred.LastUsedStep = step
	cred.FailedAttempts = 0
	cred.LockedUntil = nil
	cred.UpdatedAt = now
	return nil
}

func (s *Service) buildAccessToken(merchantID, label string, now time.Time) (string, *models.AuthToken, error) {
	raw, hash, err := generateOpaqueToken("ub_")
	if err != nil {
		return "", nil, err
	}
	tok := &models.AuthToken{
		ID:         uuid.NewString(),
		MerchantID: merchantID,
		TokenHash:  hash,
		Label:      label,
		ExpiresAt:  now.Add(s.tokenTTL),
		CreatedAt:  now,
	}
	return raw, tok, nil
}

func (s *Service) buildRecoveryCodes(merchantID string, now time.Time) ([]string, []*models.MerchantRecoveryCode, error) {
	raws := make([]string, 0, recoveryCodeCount)
	records := make([]*models.MerchantRecoveryCode, 0, recoveryCodeCount)
	for i := 0; i < recoveryCodeCount; i++ {
		buf := make([]byte, 5)
		if _, err := rand.Read(buf); err != nil {
			return nil, nil, fmt.Errorf("generate recovery code: %w", err)
		}
		raw := strings.ToUpper(hex.EncodeToString(buf))
		raws = append(raws, raw)
		records = append(records, &models.MerchantRecoveryCode{
			ID:         uuid.NewString(),
			MerchantID: merchantID,
			CodeHash:   HashValue(raw),
			CreatedAt:  now,
		})
	}
	return raws, records, nil
}
