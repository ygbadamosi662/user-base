package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"user-base/internal/middleware"
	"user-base/internal/models"
	"user-base/internal/services/auth"
	"user-base/internal/storage/repositories"
	merchantRepo "user-base/internal/storage/repositories/merchant"
)

type stubTx struct{}

func (s *stubTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubMerchantStore struct {
	merchant *models.Merchant
	token    *models.AuthToken
}

func (s *stubMerchantStore) Save(context.Context, merchantRepo.SaveMerchantDTO) (*models.Merchant, error) {
	return nil, nil
}
func (s *stubMerchantStore) FindByID(ctx context.Context, id string) (*models.Merchant, error) {
	return s.FindMerchantByID(ctx, id)
}
func (s *stubMerchantStore) FindByFilter(context.Context, merchantRepo.MerchantFilter) (*repositories.PaginationDTO[*models.Merchant], error) {
	return &repositories.PaginationDTO[*models.Merchant]{}, nil
}
func (s *stubMerchantStore) Update(context.Context, merchantRepo.SaveMerchantDTO) error { return nil }
func (s *stubMerchantStore) Delete(context.Context, string) error                       { return nil }
func (s *stubMerchantStore) CreateMerchant(context.Context, *models.Merchant) error     { return nil }
func (s *stubMerchantStore) FindMerchantByID(_ context.Context, id string) (*models.Merchant, error) {
	if s.merchant != nil && s.merchant.ID == id {
		return s.merchant, nil
	}
	return nil, models.ErrNotFound
}
func (s *stubMerchantStore) FindMerchantByEmail(context.Context, string) (*models.Merchant, error) {
	return nil, models.ErrNotFound
}
func (s *stubMerchantStore) UpdateMerchantStatus(context.Context, string, models.MerchantStatus, time.Time) error {
	return nil
}
func (s *stubMerchantStore) UpsertTOTPCredential(context.Context, *models.MerchantTOTPCredential) error {
	return nil
}
func (s *stubMerchantStore) FindTOTPCredential(context.Context, string) (*models.MerchantTOTPCredential, error) {
	return nil, models.ErrNotFound
}
func (s *stubMerchantStore) ReplaceRecoveryCodes(context.Context, string, []*models.MerchantRecoveryCode) error {
	return nil
}
func (s *stubMerchantStore) FindUnusedRecoveryCode(context.Context, string, string) (*models.MerchantRecoveryCode, error) {
	return nil, models.ErrNotFound
}
func (s *stubMerchantStore) MarkRecoveryCodeUsed(context.Context, string, time.Time) error {
	return nil
}
func (s *stubMerchantStore) CreateAuthToken(context.Context, *models.AuthToken) error { return nil }
func (s *stubMerchantStore) FindAuthTokenByHash(_ context.Context, h string) (*models.AuthToken, error) {
	if s.token != nil && s.token.TokenHash == h {
		return s.token, nil
	}
	return nil, models.ErrNotFound
}
func (s *stubMerchantStore) ListAuthTokensByMerchant(context.Context, string) ([]*models.AuthToken, error) {
	return nil, nil
}
func (s *stubMerchantStore) RevokeAuthToken(context.Context, string, string, time.Time) error {
	return nil
}
func (s *stubMerchantStore) RevokeAllAuthTokens(context.Context, string, time.Time) error {
	return nil
}

func TestRequireAuth_BearerAndBodyModes(t *testing.T) {
	rawToken := "ub_test_token_123"
	store := &stubMerchantStore{
		merchant: &models.Merchant{ID: "merch_1", Status: models.MerchantStatusActive},
		token: &models.AuthToken{
			ID:         "tok_1",
			MerchantID: "merch_1",
			TokenHash:  auth.HashValue(rawToken),
			ExpiresAt:  time.Now().Add(time.Hour),
		},
	}
	authSvc := auth.NewService(store, &stubTx{}, []byte("0123456789abcdef0123456789abcdef"), time.Hour)

	app := fiber.New()
	app.Post("/api/v1/test", middleware.RequireAuth(authSvc), func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"merchant_id": c.Locals("merchant_id")})
	})

	// 1. Bearer header mode
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/test", bytes.NewReader([]byte(`{}`)))
	req1.Header.Set("Authorization", "Bearer "+rawToken)
	resp1, err := app.Test(req1)
	if err != nil || resp1.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for Bearer mode, got status=%d err=%v", resp1.StatusCode, err)
	}

	// 2. JSON body access_token mode (VECS OS convention)
	body, _ := json.Marshal(map[string]string{"access_token": rawToken})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/test", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := app.Test(req2)
	if err != nil || resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for body access_token mode, got status=%d err=%v", resp2.StatusCode, err)
	}

	// 3. Missing token -> 401
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/test", bytes.NewReader([]byte(`{}`)))
	resp3, err := app.Test(req3)
	if err != nil || resp3.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing token, got status=%d err=%v", resp3.StatusCode, err)
	}
}
