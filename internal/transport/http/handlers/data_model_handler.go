package handlers

import (
	"github.com/gofiber/fiber/v2"

	"user-base/internal/services/datamodel"
)

// DataModelHandler exposes generic DataModel, ownership transfer, and delete/restore endpoints.
type DataModelHandler struct {
	svc *datamodel.Service
}

// NewDataModelHandler creates a new DataModelHandler.
func NewDataModelHandler(svc *datamodel.Service) *DataModelHandler {
	return &DataModelHandler{svc: svc}
}

func (h *DataModelHandler) Create(c *fiber.Ctx) error {
	var req datamodel.CreateDataModelRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	dm, err := h.svc.CreateDataModel(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(dm)
}

func (h *DataModelHandler) Get(c *fiber.Ctx) error {
	var req struct {
		DataModelID string `json:"data_model_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	dm, err := h.svc.GetDataModel(c.UserContext(), MerchantID(c), req.DataModelID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(dm)
}

func (h *DataModelHandler) List(c *fiber.Ctx) error {
	var req struct {
		IncludeDeleted bool `json:"include_deleted"`
		Limit          int  `json:"limit"`
		Offset         int  `json:"offset"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
		}
	}
	items, total, limit, offset, err := h.svc.ListDataModels(c.UserContext(), MerchantID(c), req.IncludeDeleted, req.Limit, req.Offset)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items, "total": total, "limit": limit, "offset": offset})
}

func (h *DataModelHandler) Update(c *fiber.Ctx) error {
	var req datamodel.UpdateDataModelRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	dm, err := h.svc.UpdateDataModel(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(dm)
}

func (h *DataModelHandler) ConfigurePayloads(c *fiber.Ctx) error {
	var req datamodel.ConfigurePayloadsRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	dm, err := h.svc.ConfigurePayloads(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(dm)
}

func (h *DataModelHandler) ProposeTransfer(c *fiber.Ctx) error {
	var req datamodel.ProposeTransferRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	tr, err := h.svc.ProposeOwnershipTransfer(c.UserContext(), MerchantID(c), req)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(tr)
}

func (h *DataModelHandler) AcceptTransfer(c *fiber.Ctx) error {
	var req struct {
		TransferID string `json:"transfer_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	tr, err := h.svc.AcceptOwnershipTransfer(c.UserContext(), MerchantID(c), req.TransferID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(tr)
}

func (h *DataModelHandler) RejectTransfer(c *fiber.Ctx) error {
	var req struct {
		TransferID string `json:"transfer_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	tr, err := h.svc.RejectOwnershipTransfer(c.UserContext(), MerchantID(c), req.TransferID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(tr)
}

func (h *DataModelHandler) CancelTransfer(c *fiber.Ctx) error {
	var req struct {
		TransferID string `json:"transfer_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	tr, err := h.svc.CancelOwnershipTransfer(c.UserContext(), MerchantID(c), req.TransferID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(tr)
}

func (h *DataModelHandler) ListTransfers(c *fiber.Ctx) error {
	var req struct {
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
		}
	}
	items, total, limit, offset, err := h.svc.ListTransfers(c.UserContext(), MerchantID(c), req.Limit, req.Offset)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items, "total": total, "limit": limit, "offset": offset})
}

func (h *DataModelHandler) OwnershipHistory(c *fiber.Ctx) error {
	var req struct {
		DataModelID string `json:"data_model_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	items, err := h.svc.ListOwnershipHistory(c.UserContext(), MerchantID(c), req.DataModelID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

func (h *DataModelHandler) InitiateDelete(c *fiber.Ctx) error {
	var req struct {
		DataModelID string `json:"data_model_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	res, err := h.svc.InitiateDeleteDataModel(c.UserContext(), MerchantID(c), req.DataModelID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *DataModelHandler) ConfirmDelete(c *fiber.Ctx) error {
	var req struct {
		DataModelID       string `json:"data_model_id"`
		ConfirmationToken string `json:"confirmation_token"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if err := h.svc.ConfirmDeleteDataModel(c.UserContext(), MerchantID(c), req.DataModelID, req.ConfirmationToken); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"deleted": true})
}

func (h *DataModelHandler) InitiateRestore(c *fiber.Ctx) error {
	var req struct {
		DataModelID string `json:"data_model_id"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	res, err := h.svc.InitiateRestoreDataModel(c.UserContext(), MerchantID(c), req.DataModelID)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}

func (h *DataModelHandler) ConfirmRestore(c *fiber.Ctx) error {
	var req struct {
		DataModelID       string `json:"data_model_id"`
		ConfirmationToken string `json:"confirmation_token"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(ErrorResponse{Error: "bad_request", Message: "invalid JSON body"})
	}
	if err := h.svc.ConfirmRestoreDataModel(c.UserContext(), MerchantID(c), req.DataModelID, req.ConfirmationToken); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"restored": true})
}
