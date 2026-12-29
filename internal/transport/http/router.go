package http

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/services"
	"user-base/internal/transport/http/handlers"
)

func setupRouter(app *fiber.App, svcs *services.Container) {
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"status": "ok", "service": "user-base"})
	})

	authH := handlers.NewAuthHandler(svcs.Auth)
	dmH := handlers.NewDataModelHandler(svcs.DataModel)
	plH := handlers.NewPayloadHandler(svcs.Payload)
	diH := handlers.NewDataInstanceHandler(svcs.DataInstance, svcs.Media)

	// Public onboarding & recovery endpoints (TOTP / recovery-code gated internally)
	app.Post("/auth/register", authH.Register)
	app.Post("/auth/totp/verify-enrollment", authH.VerifyEnrollment)
	app.Post("/auth/totp/recover", authH.RecoverAuthenticator)

	// Token-authenticated routes (supports both Bearer header and JSON body access_token)
	protected := app.Group("", RequireAuth(svcs.Auth))

	// Sensitive token lifecycle operations (also require TOTP inside service)
	protected.Post("/auth/tokens/rotate", authH.RotateToken)
	protected.Post("/auth/tokens/replace", authH.ReplaceToken)
	protected.Post("/auth/tokens/revoke", authH.RevokeToken)

	// DataModels
	protected.Post("/data-models/create", dmH.Create)
	protected.Post("/data-models/get", dmH.Get)
	protected.Post("/data-models/list", dmH.List)
	protected.Post("/data-models/update", dmH.Update)
	protected.Post("/data-models/payload-config/update", dmH.ConfigurePayloads)

	// Ownership transfers & provenance
	protected.Post("/data-models/transfers/propose", dmH.ProposeTransfer)
	protected.Post("/data-models/transfers/accept", dmH.AcceptTransfer)
	protected.Post("/data-models/transfers/reject", dmH.RejectTransfer)
	protected.Post("/data-models/transfers/cancel", dmH.CancelTransfer)
	protected.Post("/data-models/transfers/list", dmH.ListTransfers)
	protected.Post("/data-models/ownership-history", dmH.OwnershipHistory)

	// DataModel delete/restore ceremony
	protected.Post("/data-models/delete/initiate", dmH.InitiateDelete)
	protected.Post("/data-models/delete/confirm", dmH.ConfirmDelete)
	protected.Post("/data-models/restore/initiate", dmH.InitiateRestore)
	protected.Post("/data-models/restore/confirm", dmH.ConfirmRestore)

	// Payloads & fields
	protected.Post("/payloads/create", plH.Create)
	protected.Post("/payloads/get", plH.Get)
	protected.Post("/payloads/list", plH.List)
	protected.Post("/payloads/update", plH.Update)
	protected.Post("/payloads/version", plH.Version)
	protected.Post("/payloads/clone", plH.Clone)
	protected.Post("/payloads/delete", plH.Delete)
	protected.Post("/payloads/fields/add", plH.AddField)
	protected.Post("/payloads/fields/update", plH.UpdateField)
	protected.Post("/payloads/fields/reorder", plH.ReorderFields)
	protected.Post("/payloads/fields/delete", plH.DeleteField)
	protected.Post("/payloads/mandates/add", plH.AddMandate)
	protected.Post("/payloads/mandates/update", plH.UpdateMandate)
	protected.Post("/payloads/mandates/delete", plH.DeleteMandate)

	// Generic DataInstances & Media presign
	protected.Post("/data-models/instances", diH.Create)
	protected.Post("/data-models/instances/get", diH.Get)
	protected.Post("/data-models/instances/query", diH.Query)
	protected.Post("/data-models/instances/update", diH.Update)
	protected.Post("/data-models/instances/delete", diH.SoftDelete)
	protected.Post("/data-models/instances/transition", diH.Transition)
	protected.Post("/data-models/instances/evaluate", diH.Evaluate)
	protected.Post("/media/presign-upload", diH.PresignMediaUpload)
}
