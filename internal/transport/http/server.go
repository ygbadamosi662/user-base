package http

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/services"
)

// Setup initializes the Fiber HTTP application, middlewares, and generic routes.
func Setup(cfg Config, svcs *services.Container) (*fiber.App, error) {
	app := fiber.New(fiber.Config{
		AppName:      "UserBase HTTP Gateway",
		ServerHeader: "user-base",
	})

	setupMiddlewares(app)
	setupRouter(app, svcs)

	return app, nil
}
