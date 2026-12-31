package routes

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/services"
	"user-base/internal/transport/http/handlers"
)

func RegisterPayloadRoutes(api fiber.Router, svcs *services.Container) {
	h := handlers.NewPayloadHandler(svcs.Payload)

	api.Post("/payloads/create", h.Create)
	api.Post("/payloads/get", h.Get)
	api.Post("/payloads/list", h.List)
	api.Post("/payloads/update", h.Update)
	api.Post("/payloads/version", h.Version)
	api.Post("/payloads/clone", h.Clone)
	api.Post("/payloads/delete", h.Delete)

	api.Post("/payloads/fields/add", h.AddField)
	api.Post("/payloads/fields/update", h.UpdateField)
	api.Post("/payloads/fields/reorder", h.ReorderFields)
	api.Post("/payloads/fields/delete", h.DeleteField)

	api.Post("/payloads/mandates/add", h.AddMandate)
	api.Post("/payloads/mandates/update", h.UpdateMandate)
	api.Post("/payloads/mandates/delete", h.DeleteMandate)
}
