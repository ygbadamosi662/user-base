package payload

import (
	"user-base/internal/models"
	"user-base/internal/storage/repositories"
)

type SavePayloadDTO struct {
	ID          string
	DataModelID string
	Name        string
	Description string
	Status      models.LifecycleStatus
}

type PayloadFilter struct {
	DataModelID    string
	IncludeDeleted bool
	Page           int
	Size           int
}

type PayloadPaginationDTO = repositories.PaginationDTO[*models.Payload]
