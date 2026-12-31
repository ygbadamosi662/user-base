package http

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/middleware"
	"user-base/internal/services"
	"user-base/internal/transport/http/routes"
)

func setupRouter(app *fiber.App, svcs *services.Container) {
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "ok", "service": "user-base"})
	})

	apiV1 := app.Group("/api/v1")

	// Public onboarding & recovery endpoints (TOTP / recovery-code gated internally)
	routes.RegisterPublicAuthRoutes(apiV1, svcs)

	// Token-authenticated routes (supports both Bearer header and JSON body access_token)
	protected := apiV1.Group("", middleware.RequireAuth(svcs.Auth))
	routes.RegisterProtectedAuthRoutes(protected, svcs)
	routes.RegisterDataModelRoutes(protected, svcs)
	routes.RegisterPayloadRoutes(protected, svcs)
	routes.RegisterDataInstanceRoutes(protected, svcs)
}
