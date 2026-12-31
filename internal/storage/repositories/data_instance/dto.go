package data_instance

import (
	"user-base/internal/models"
	"user-base/internal/storage/repositories"
)

type SaveDataInstanceDTO struct {
	ID          string
	DataModelID string
	PayloadID   string
	Data        map[string]any
	Status      models.LifecycleStatus
}

type DataInstanceFilter struct {
	DataModelID    string
	IncludeDeleted bool
	Page           int
	Size           int
}

type DataInstancePaginationDTO = repositories.PaginationDTO[*models.DataInstance]
