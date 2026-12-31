package merchant

import (
	"user-base/internal/models"
	"user-base/internal/storage/repositories"
)

type SaveMerchantDTO struct {
	ID     string
	Name   string
	Email  string
	Status models.MerchantStatus
}

type MerchantFilter struct {
	Email  string
	Status string
	Page   int
	Size   int
}

type MerchantPaginationDTO = repositories.PaginationDTO[*models.Merchant]
