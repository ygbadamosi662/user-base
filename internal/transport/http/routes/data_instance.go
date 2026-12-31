package routes

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/services"
	"user-base/internal/transport/http/handlers"
)

func RegisterDataInstanceRoutes(api fiber.Router, svcs *services.Container) {
	h := handlers.NewDataInstanceHandler(svcs.DataInstance, svcs.Media)

	api.Post("/data-models/instances", h.Create)
	api.Post("/data-models/instances/get", h.Get)
	api.Post("/data-models/instances/query", h.Query)
	api.Post("/data-models/instances/update", h.Update)
	api.Post("/data-models/instances/delete", h.SoftDelete)
	api.Post("/data-models/instances/transition", h.Transition)
	api.Post("/data-models/instances/evaluate", h.Evaluate)
	api.Post("/media/presign-upload", h.PresignMediaUpload)
}
