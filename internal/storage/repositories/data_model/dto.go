package data_model

import (
	"user-base/internal/models"
	"user-base/internal/storage/repositories"
)

type SaveDataModelDTO struct {
	ID          string
	OwnerID     string
	Name        string
	Description string
	Status      models.LifecycleStatus
}

type DataModelFilter struct {
	OwnerID        string
	IncludeDeleted bool
	Page           int
	Size           int
}

type DataModelPaginationDTO = repositories.PaginationDTO[*models.DataModel]
