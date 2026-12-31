package routes

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/services"
	"user-base/internal/transport/http/handlers"
)

func RegisterDataModelRoutes(api fiber.Router, svcs *services.Container) {
	h := handlers.NewDataModelHandler(svcs.DataModel)

	api.Post("/data-models/create", h.Create)
	api.Post("/data-models/get", h.Get)
	api.Post("/data-models/list", h.List)
	api.Post("/data-models/update", h.Update)
	api.Post("/data-models/payload-config/update", h.ConfigurePayloads)

	api.Post("/data-models/transfers/propose", h.ProposeTransfer)
	api.Post("/data-models/transfers/accept", h.AcceptTransfer)
	api.Post("/data-models/transfers/reject", h.RejectTransfer)
	api.Post("/data-models/transfers/cancel", h.CancelTransfer)
	api.Post("/data-models/transfers/list", h.ListTransfers)
	api.Post("/data-models/ownership-history", h.OwnershipHistory)

	api.Post("/data-models/delete/initiate", h.InitiateDelete)
	api.Post("/data-models/delete/confirm", h.ConfirmDelete)
	api.Post("/data-models/restore/initiate", h.InitiateRestore)
	api.Post("/data-models/restore/confirm", h.ConfirmRestore)
}
