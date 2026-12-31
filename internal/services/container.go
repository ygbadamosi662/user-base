package services

import (
	"context"
	"fmt"

	"user-base/internal/config"
	"user-base/internal/services/auth"
	"user-base/internal/services/datainstance"
	"user-base/internal/services/datamodel"
	"user-base/internal/services/media"
	"user-base/internal/services/payload"
	"user-base/internal/storage"
	"user-base/internal/storage/repositories"
	dataInstanceRepo "user-base/internal/storage/repositories/data_instance"
	dataModelRepo "user-base/internal/storage/repositories/data_model"
	merchantRepo "user-base/internal/storage/repositories/merchant"
	payloadRepo "user-base/internal/storage/repositories/payload"
)

// Container holds singletons of all domain services.
type Container struct {
	Auth         *auth.Service
	Media        media.MediaStorageProvider
	DataModel    *datamodel.Service
	Payload      *payload.Service
	DataInstance *datainstance.Service
}

// NewContainer initializes repositories with the provided storage driver and wires domain services.
func NewContainer(ctx context.Context, driver *storage.Driver, cfg config.Config) (*Container, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is required to initialize services")
	}

	txMgr, err := repositories.NewTxManager(driver)
	if err != nil {
		return nil, fmt.Errorf("initialize tx manager: %w", err)
	}
	merchStore, err := merchantRepo.NewMerchantRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("initialize merchant repository: %w", err)
	}
	dmStore, err := dataModelRepo.NewDataModelRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("initialize data_model repository: %w", err)
	}
	plStore, err := payloadRepo.NewPayloadRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("initialize payload repository: %w", err)
	}
	diStore, err := dataInstanceRepo.NewDataInstanceRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("initialize data_instance repository: %w", err)
	}

	mediaProvider, err := media.NewS3MediaProvider(ctx, media.S3Config{
		Region:          cfg.AWSRegion,
		AccessKeyID:     cfg.AWSAccessKeyID,
		SecretAccessKey: cfg.AWSSecretAccessKey,
		Bucket:          cfg.S3Bucket,
		Endpoint:        cfg.S3Endpoint,
		PresignTTL:      cfg.S3PresignTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize media provider: %w", err)
	}

	return &Container{
		Auth:         auth.NewService(merchStore, txMgr, cfg.TOTPEncryptionKey, cfg.AuthTokenTTL),
		Media:        mediaProvider,
		DataModel:    datamodel.NewService(dmStore, merchStore, plStore, diStore, txMgr),
		Payload:      payload.NewService(plStore, dmStore, txMgr),
		DataInstance: datainstance.NewService(diStore, dmStore, plStore, mediaProvider, txMgr),
	}, nil
}
