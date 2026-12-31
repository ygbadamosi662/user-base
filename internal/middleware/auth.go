package middleware

import (
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v2"

	"user-base/internal/services/auth"
	"user-base/internal/transport/http/handlers"
)

const localMerchantIDKey = "merchant_id"

// RequireAuth validates an access token from either:
// 1. Authorization: Bearer <token> (ordinary merchant API access)
// 2. JSON request body "access_token" field (VECS OS integration convention)
func RequireAuth(authSvc *auth.Service) fiber.Handler {
	return func(c *fiber.Ctx) error {
		token := extractToken(c)
		if token == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(handlers.ErrorResponse{
				Error:   "unauthorized",
				Message: "Missing access token (provide Authorization: Bearer <token> or access_token in request body)",
			})
		}

		merchant, _, err := authSvc.ValidateAccessToken(c.UserContext(), token)
		if err != nil {
			return handlers.WriteError(c, err)
		}

		c.Locals(localMerchantIDKey, merchant.ID)
		return c.Next()
	}
}

func extractToken(c *fiber.Ctx) string {
	authHeader := strings.TrimSpace(c.Get("Authorization"))
	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			if tok := strings.TrimSpace(parts[1]); tok != "" {
				return tok
			}
		}
	}

	body := c.Body()
	if len(body) > 0 {
		var payload struct {
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(body, &payload); err == nil {
			if tok := strings.TrimSpace(payload.AccessToken); tok != "" {
				return tok
			}
		}
	}
	return ""
}
