package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"user-base/internal/models"
	"user-base/internal/services/auth"
	"user-base/internal/storage/repositories"
	merchantRepo "user-base/internal/storage/repositories/merchant"
)

type fakeTxManager struct{}

func (f *fakeTxManager) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type fakeMerchantStore struct {
	merchants     map[string]*models.Merchant
	totp          map[string]*models.MerchantTOTPCredential
	recoveryCodes map[string][]*models.MerchantRecoveryCode
	tokens        map[string]*models.AuthToken
}

func newFakeMerchantStore() *fakeMerchantStore {
	return &fakeMerchantStore{
		merchants:     make(map[string]*models.Merchant),
		totp:          make(map[string]*models.MerchantTOTPCredential),
		recoveryCodes: make(map[string][]*models.MerchantRecoveryCode),
		tokens:        make(map[string]*models.AuthToken),
	}
}

func (s *fakeMerchantStore) Save(_ context.Context, dto merchantRepo.SaveMerchantDTO) (*models.Merchant, error) {
	m := &models.Merchant{ID: dto.ID, Name: dto.Name, Email: dto.Email, Status: dto.Status}
	s.merchants[m.ID] = m
	return m, nil
}
func (s *fakeMerchantStore) FindByID(ctx context.Context, id string) (*models.Merchant, error) {
	return s.FindMerchantByID(ctx, id)
}
func (s *fakeMerchantStore) FindByFilter(context.Context, merchantRepo.MerchantFilter) (*repositories.PaginationDTO[*models.Merchant], error) {
	return &repositories.PaginationDTO[*models.Merchant]{}, nil
}
func (s *fakeMerchantStore) Update(context.Context, merchantRepo.SaveMerchantDTO) error { return nil }
func (s *fakeMerchantStore) Delete(context.Context, string) error                       { return nil }

func (s *fakeMerchantStore) CreateMerchant(_ context.Context, m *models.Merchant) error {
	cp := *m
	s.merchants[m.ID] = &cp
	return nil
}

func (s *fakeMerchantStore) FindMerchantByID(_ context.Context, id string) (*models.Merchant, error) {
	m, ok := s.merchants[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *m
	return &cp, nil
}

func (s *fakeMerchantStore) FindMerchantByEmail(_ context.Context, email string) (*models.Merchant, error) {
	for _, m := range s.merchants {
		if strings.EqualFold(m.Email, email) {
			cp := *m
			return &cp, nil
		}
	}
	return nil, models.ErrNotFound
}

func (s *fakeMerchantStore) UpdateMerchantStatus(_ context.Context, id string, status models.MerchantStatus, updatedAt time.Time) error {
	m, ok := s.merchants[id]
	if !ok {
		return models.ErrNotFound
	}
	m.Status = status
	m.UpdatedAt = updatedAt
	return nil
}

func (s *fakeMerchantStore) UpsertTOTPCredential(_ context.Context, cred *models.MerchantTOTPCredential) error {
	cp := *cred
	s.totp[cred.MerchantID] = &cp
	return nil
}

func (s *fakeMerchantStore) FindTOTPCredential(_ context.Context, merchantID string) (*models.MerchantTOTPCredential, error) {
	c, ok := s.totp[merchantID]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (s *fakeMerchantStore) ReplaceRecoveryCodes(_ context.Context, merchantID string, codes []*models.MerchantRecoveryCode) error {
	s.recoveryCodes[merchantID] = codes
	return nil
}

func (s *fakeMerchantStore) FindUnusedRecoveryCode(_ context.Context, merchantID, codeHash string) (*models.MerchantRecoveryCode, error) {
	for _, c := range s.recoveryCodes[merchantID] {
		if c.CodeHash == codeHash && c.UsedAt == nil {
			cp := *c
			return &cp, nil
		}
	}
	return nil, models.ErrNotFound
}

func (s *fakeMerchantStore) MarkRecoveryCodeUsed(_ context.Context, id string, usedAt time.Time) error {
	for _, list := range s.recoveryCodes {
		for _, c := range list {
			if c.ID == id {
				c.UsedAt = &usedAt
				return nil
			}
		}
	}
	return models.ErrNotFound
}

func (s *fakeMerchantStore) CreateAuthToken(_ context.Context, token *models.AuthToken) error {
	cp := *token
	s.tokens[token.TokenHash] = &cp
	return nil
}

func (s *fakeMerchantStore) FindAuthTokenByHash(_ context.Context, tokenHash string) (*models.AuthToken, error) {
	t, ok := s.tokens[tokenHash]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *t
	return &cp, nil
}

func (s *fakeMerchantStore) ListAuthTokensByMerchant(_ context.Context, merchantID string) ([]*models.AuthToken, error) {
	var out []*models.AuthToken
	for _, t := range s.tokens {
		if t.MerchantID == merchantID {
			cp := *t
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (s *fakeMerchantStore) RevokeAuthToken(_ context.Context, tokenID, merchantID string, revokedAt time.Time) error {
	for _, t := range s.tokens {
		if t.ID == tokenID && t.MerchantID == merchantID && t.RevokedAt == nil {
			t.RevokedAt = &revokedAt
			return nil
		}
	}
	return models.ErrNotFound
}

func (s *fakeMerchantStore) RevokeAllAuthTokens(_ context.Context, merchantID string, revokedAt time.Time) error {
	for _, t := range s.tokens {
		if t.MerchantID == merchantID && t.RevokedAt == nil {
			t.RevokedAt = &revokedAt
		}
	}
	return nil
}

func TestMerchantOnboardingTOTPAndTokenLifecycle(t *testing.T) {
	ctx := context.Background()
	store := newFakeMerchantStore()
	key := []byte("0123456789abcdef0123456789abcdef")
	svc := auth.NewService(store, &fakeTxManager{}, key, time.Hour)

	reg, err := svc.RegisterMerchant(ctx, auth.RegisterRequest{
		Name:  "Acme Store",
		Email: "owner@acme.test",
	})
	if err != nil {
		t.Fatalf("RegisterMerchant failed: %v", err)
	}
	if reg.Merchant.Status != models.MerchantStatusPendingEnrollment {
		t.Fatalf("expected pending_enrollment, got %s", reg.Merchant.Status)
	}
	if !strings.HasPrefix(reg.OTPAuthURI, "otpauth://totp/") {
		t.Fatalf("expected otpauth URI, got %s", reg.OTPAuthURI)
	}
	if !strings.HasPrefix(reg.QRCodeDataURL, "data:image/png;base64,") {
		t.Fatalf("expected PNG QR code data URL, got %s", reg.QRCodeDataURL)
	}

	code, _, err := auth.ComputeTOTPCode(reg.ManualSecret, time.Now())
	if err != nil {
		t.Fatalf("ComputeTOTPCode failed: %v", err)
	}
	enrolled, err := svc.VerifyTOTPEnrollment(ctx, auth.VerifyEnrollmentRequest{
		MerchantID: reg.Merchant.ID,
		TOTPCode:   code,
	})
	if err != nil {
		t.Fatalf("VerifyTOTPEnrollment failed: %v", err)
	}
	if enrolled.AccessToken == "" || len(enrolled.RecoveryCodes) == 0 {
		t.Fatalf("expected access token and recovery codes")
	}

	// Token validates
	m, tok, err := svc.ValidateAccessToken(ctx, enrolled.AccessToken)
	if err != nil {
		t.Fatalf("ValidateAccessToken failed: %v", err)
	}
	if m.ID != reg.Merchant.ID || tok.ID != enrolled.Token.ID {
		t.Fatalf("unexpected merchant or token")
	}

	// Replay protection: reusing the same TOTP code in the same step must fail
	if _, err := svc.RotateAccessToken(ctx, auth.SensitiveTokenRequest{
		MerchantID: reg.Merchant.ID,
		TOTPCode:   code,
		TokenID:    enrolled.Token.ID,
	}); !errors.Is(err, models.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized on TOTP replay, got %v", err)
	}

	// Next TOTP step succeeds for token replacement
	nextCode, _, err := auth.ComputeTOTPCode(reg.ManualSecret, time.Now().Add(30*time.Second))
	if err != nil {
		t.Fatalf("ComputeTOTPCode next step failed: %v", err)
	}
	replaced, err := svc.ReplaceAccessToken(ctx, auth.SensitiveTokenRequest{
		MerchantID: reg.Merchant.ID,
		TOTPCode:   nextCode,
	})
	if err != nil {
		t.Fatalf("ReplaceAccessToken failed: %v", err)
	}
	if _, _, err := svc.ValidateAccessToken(ctx, enrolled.AccessToken); !errors.Is(err, models.ErrUnauthorized) {
		t.Fatalf("expected old token to be revoked, got %v", err)
	}
	if _, _, err := svc.ValidateAccessToken(ctx, replaced.AccessToken); err != nil {
		t.Fatalf("expected replacement token to be valid, got %v", err)
	}

	// Recovery code resets authenticator and revokes all tokens
	recovered, err := svc.RecoverAuthenticator(ctx, auth.RecoverAuthenticatorRequest{
		MerchantID:   reg.Merchant.ID,
		RecoveryCode: enrolled.RecoveryCodes[0],
	})
	if err != nil {
		t.Fatalf("RecoverAuthenticator failed: %v", err)
	}
	if recovered.ManualSecret == reg.ManualSecret {
		t.Fatalf("expected new TOTP secret after recovery")
	}
	if _, _, err := svc.ValidateAccessToken(ctx, replaced.AccessToken); !errors.Is(err, models.ErrUnauthorized) {
		t.Fatalf("expected all tokens revoked after recovery, got %v", err)
	}
}
