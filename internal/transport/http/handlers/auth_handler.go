package handlers

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/services/auth"
)

// AuthHandler exposes merchant onboarding, TOTP enrollment/recovery, and token lifecycle endpoints.
type AuthHandler struct {
	svc *auth.Service
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(svc *auth.Service) *AuthHandler {
	return &AuthHandler{svc: svc}
}

func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var req auth.RegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	res, err := h.svc.RegisterMerchant(c.UserContext(), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(res)
}

func (h *AuthHandler) VerifyEnrollment(c *fiber.Ctx) error {
	var req auth.VerifyEnrollmentRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	res, err := h.svc.VerifyTOTPEnrollment(c.UserContext(), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *AuthHandler) RotateToken(c *fiber.Ctx) error {
	var req auth.SensitiveTokenRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if req.MerchantID == "" {
		req.MerchantID = MerchantID(c)
	}
	res, err := h.svc.RotateAccessToken(c.UserContext(), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *AuthHandler) ReplaceToken(c *fiber.Ctx) error {
	var req auth.SensitiveTokenRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if req.MerchantID == "" {
		req.MerchantID = MerchantID(c)
	}
	res, err := h.svc.ReplaceAccessToken(c.UserContext(), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *AuthHandler) RevokeToken(c *fiber.Ctx) error {
	var req auth.SensitiveTokenRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if req.MerchantID == "" {
		req.MerchantID = MerchantID(c)
	}
	if err := h.svc.RevokeAccessToken(c.UserContext(), req); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"revoked": true})
}

func (h *AuthHandler) RecoverAuthenticator(c *fiber.Ctx) error {
	var req auth.RecoverAuthenticatorRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	res, err := h.svc.RecoverAuthenticator(c.UserContext(), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}
