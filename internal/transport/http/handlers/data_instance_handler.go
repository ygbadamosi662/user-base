package handlers

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/models"
	"user-base/internal/services/datainstance"
	"user-base/internal/services/media"
)

// DataInstanceHandler exposes generic DataInstance CRUD, querying, and media presigning endpoints.
type DataInstanceHandler struct {
	svc           *datainstance.Service
	mediaProvider media.MediaStorageProvider
}

// NewDataInstanceHandler creates a new DataInstanceHandler.
func NewDataInstanceHandler(svc *datainstance.Service, mediaProvider media.MediaStorageProvider) *DataInstanceHandler {
	return &DataInstanceHandler{svc: svc, mediaProvider: mediaProvider}
}

func (h *DataInstanceHandler) Create(c *fiber.Ctx) error {
	var req datainstance.CreateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	inst, err := h.svc.Create(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(inst)
}

func (h *DataInstanceHandler) Get(c *fiber.Ctx) error {
	var req datainstance.GetRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	inst, err := h.svc.Get(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(inst)
}

func (h *DataInstanceHandler) Query(c *fiber.Ctx) error {
	var req models.QueryDataInstancesRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	res, err := h.svc.Query(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *DataInstanceHandler) Update(c *fiber.Ctx) error {
	var req datainstance.UpdateRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	res, err := h.svc.UpdateWithTransition(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	if res.TransitionedOccurred {
		return c.Status(fiber.StatusOK).JSON(res)
	}
	return c.Status(fiber.StatusOK).JSON(res.DataInstance)
}

func (h *DataInstanceHandler) Transition(c *fiber.Ctx) error {
	var req datainstance.TransitionRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	res, err := h.svc.TransitionInstance(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *DataInstanceHandler) Evaluate(c *fiber.Ctx) error {
	var req struct {
		DataModelID    string `json:"data_model_id"`
		DataInstanceID string `json:"data_instance_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	inst, evalErrs, err := h.svc.EvaluateInstance(c.UserContext(), MerchantID(c), req.DataModelID, req.DataInstanceID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"data_instance":     inst,
		"transitioned":      inst.Transitioned,
		"validation_errors": evalErrs,
	})
}

func (h *DataInstanceHandler) SoftDelete(c *fiber.Ctx) error {
	var req struct {
		DataModelID    string `json:"data_model_id"`
		DataInstanceID string `json:"data_instance_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if err := h.svc.SoftDelete(c.UserContext(), MerchantID(c), req.DataModelID, req.DataInstanceID); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"deleted": true})
}

func (h *DataInstanceHandler) PresignMediaUpload(c *fiber.Ctx) error {
	var req media.PresignUploadRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	req.OwnerID = MerchantID(c)
	res, err := h.mediaProvider.PresignUpload(c.UserContext(), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}
