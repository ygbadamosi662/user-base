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
	pgrepo "user-base/internal/storage/repositories/postgres"
)

// Container wires all domain services and infrastructure providers.
type Container struct {
	Auth         *auth.Service
	Media        media.MediaStorageProvider
	DataModel    *datamodel.Service
	Payload      *payload.Service
	DataInstance *datainstance.Service
}

// NewContainer initializes repositories and domain services from the active storage driver and config.
func NewContainer(ctx context.Context, driver *storage.Driver, cfg config.Config) (*Container, error) {
	if driver == nil || driver.Postgres == nil {
		return nil, fmt.Errorf("postgres storage driver is not initialized")
	}

	txMgr := pgrepo.NewTxManager(driver.Postgres)
	merchantRepo := pgrepo.NewMerchantRepository(driver.Postgres)
	dmRepo := pgrepo.NewDataModelRepository(driver.Postgres)
	payloadRepo := pgrepo.NewPayloadRepository(driver.Postgres)
	instanceRepo := pgrepo.NewDataInstanceRepository(driver.Postgres)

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
		Auth:         auth.NewService(merchantRepo, txMgr, cfg.TOTPEncryptionKey, cfg.AuthTokenTTL),
		Media:        mediaProvider,
		DataModel:    datamodel.NewService(dmRepo, merchantRepo, payloadRepo, instanceRepo, txMgr),
		Payload:      payload.NewService(payloadRepo, dmRepo, txMgr),
		DataInstance: datainstance.NewService(instanceRepo, dmRepo, payloadRepo, mediaProvider, txMgr),
	}, nil
}
