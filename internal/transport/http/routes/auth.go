package routes

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/services"
	"user-base/internal/transport/http/handlers"
)

func RegisterPublicAuthRoutes(api fiber.Router, svcs *services.Container) {
	h := handlers.NewAuthHandler(svcs.Auth)
	api.Post("/auth/register", h.Register)
	api.Post("/auth/totp/verify-enrollment", h.VerifyEnrollment)
	api.Post("/auth/totp/recover", h.RecoverAuthenticator)
}

func RegisterProtectedAuthRoutes(api fiber.Router, svcs *services.Container) {
	h := handlers.NewAuthHandler(svcs.Auth)
	api.Post("/auth/tokens/rotate", h.RotateToken)
	api.Post("/auth/tokens/replace", h.ReplaceToken)
	api.Post("/auth/tokens/revoke", h.RevokeToken)
}
