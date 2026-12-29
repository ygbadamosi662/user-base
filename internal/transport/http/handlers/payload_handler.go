package handlers

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/services/payload"
)

// PayloadHandler exposes unversioned Payload and Field configuration endpoints.
type PayloadHandler struct {
	svc *payload.Service
}

// NewPayloadHandler creates a new PayloadHandler.
func NewPayloadHandler(svc *payload.Service) *PayloadHandler {
	return &PayloadHandler{svc: svc}
}

func (h *PayloadHandler) Create(c *fiber.Ctx) error {
	var req payload.CreatePayloadRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	p, err := h.svc.CreatePayload(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(p)
}

func (h *PayloadHandler) Get(c *fiber.Ctx) error {
	var req struct {
		PayloadID string `json:"payload_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	p, err := h.svc.GetPayload(c.UserContext(), MerchantID(c), req.PayloadID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(p)
}

func (h *PayloadHandler) List(c *fiber.Ctx) error {
	var req struct {
		DataModelID    string `json:"data_model_id"`
		IncludeDeleted bool   `json:"include_deleted"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	items, err := h.svc.ListPayloads(c.UserContext(), MerchantID(c), req.DataModelID, req.IncludeDeleted)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

func (h *PayloadHandler) Update(c *fiber.Ctx) error {
	var req payload.UpdatePayloadRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	p, err := h.svc.UpdatePayload(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(p)
}

func (h *PayloadHandler) AddField(c *fiber.Ctx) error {
	var req payload.FieldInputRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	f, err := h.svc.AddField(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(f)
}

func (h *PayloadHandler) UpdateField(c *fiber.Ctx) error {
	var req payload.FieldInputRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	f, err := h.svc.UpdateField(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(f)
}

func (h *PayloadHandler) ReorderFields(c *fiber.Ctx) error {
	var req struct {
		PayloadID  string         `json:"payload_id"`
		FieldOrder map[string]int `json:"field_order"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if err := h.svc.ReorderFields(c.UserContext(), MerchantID(c), req.PayloadID, req.FieldOrder); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"reordered": true})
}

func (h *PayloadHandler) DeleteField(c *fiber.Ctx) error {
	var req struct {
		FieldID string `json:"field_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if err := h.svc.DeleteField(c.UserContext(), MerchantID(c), req.FieldID); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"deleted": true})
}

func (h *PayloadHandler) Version(c *fiber.Ctx) error {
	var req struct {
		PayloadID string `json:"payload_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	p, err := h.svc.VersionPayload(c.UserContext(), MerchantID(c), req.PayloadID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(p)
}

func (h *PayloadHandler) Clone(c *fiber.Ctx) error {
	var req payload.ClonePayloadRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	p, err := h.svc.ClonePayload(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(p)
}

func (h *PayloadHandler) Delete(c *fiber.Ctx) error {
	var req struct {
		PayloadID string `json:"payload_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if err := h.svc.SoftDeletePayload(c.UserContext(), MerchantID(c), req.PayloadID); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"deleted": true})
}

func (h *PayloadHandler) AddMandate(c *fiber.Ctx) error {
	var req payload.TransitionMandateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	m, err := h.svc.AddTransitionMandate(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(m)
}

func (h *PayloadHandler) UpdateMandate(c *fiber.Ctx) error {
	var req payload.TransitionMandateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	m, err := h.svc.UpdateTransitionMandate(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

func (h *PayloadHandler) DeleteMandate(c *fiber.Ctx) error {
	var req struct {
		MandateID string `json:"mandate_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if err := h.svc.DeleteTransitionMandate(c.UserContext(), MerchantID(c), req.MandateID); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"deleted": true})
}
