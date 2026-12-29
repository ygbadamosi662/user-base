package media

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"

	"user-base/internal/models"
)

// PresignUploadRequest requests a presigned external upload URL for a media field.
type PresignUploadRequest struct {
	OwnerID          string `json:"owner_id"`
	Category         string `json:"category"`
	ContentType      string `json:"content_type"`
	OriginalFilename string `json:"original_filename"`
	SizeBytes        int64  `json:"size_bytes"`
}

// PresignUploadResult returns the presigned upload URL and metadata to store in a DataInstance media field.
type PresignUploadResult struct {
	UploadURL string                `json:"upload_url"`
	ExpiresAt time.Time             `json:"expires_at"`
	Reference models.MediaReference `json:"reference"`
}

// MediaStorageProvider defines the external object-storage boundary (e.g. AWS S3).
// UserBase never stores underlying file bytes.
type MediaStorageProvider interface {
	PresignUpload(ctx context.Context, req PresignUploadRequest) (*PresignUploadResult, error)
	PresignDownload(ctx context.Context, ref models.MediaReference) (string, error)
	ValidateReference(ref models.MediaReference, cfg models.FieldTypeConfig) error
}

// S3Config configures the AWS S3 media provider.
type S3Config struct {
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	Endpoint        string
	PresignTTL      time.Duration
}

// S3MediaProvider implements MediaStorageProvider using AWS S3 presigned URLs.
type S3MediaProvider struct {
	bucket     string
	presigner  *s3.PresignClient
	presignTTL time.Duration
	configured bool
}

// NewS3MediaProvider initializes an AWS S3 presign client if S3_BUCKET is configured.
func NewS3MediaProvider(ctx context.Context, cfg S3Config) (*S3MediaProvider, error) {
	if strings.TrimSpace(cfg.Bucket) == "" {
		return &S3MediaProvider{configured: false}, nil
	}
	ttl := cfg.PresignTTL
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}

	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(cfg.Region),
	}
	if cfg.AccessKeyID != "" && cfg.SecretAccessKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		))
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("load AWS config for S3 media provider: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
			o.UsePathStyle = true
		}
	})

	return &S3MediaProvider{
		bucket:     cfg.Bucket,
		presigner:  s3.NewPresignClient(client),
		presignTTL: ttl,
		configured: true,
	}, nil
}

// PresignUpload generates a short-lived S3 PUT URL and returns the MediaReference metadata.
func (p *S3MediaProvider) PresignUpload(ctx context.Context, req PresignUploadRequest) (*PresignUploadResult, error) {
	if !p.configured {
		return nil, fmt.Errorf("external S3 media storage is not configured: %w", models.ErrValidation)
	}
	category := strings.ToLower(strings.TrimSpace(req.Category))
	contentType := strings.ToLower(strings.TrimSpace(req.ContentType))
	if category == "" || contentType == "" {
		return nil, fmt.Errorf("category and content_type are required: %w", models.ErrValidation)
	}
	if !isCategoryCompatibleWithMime(category, contentType) {
		return nil, fmt.Errorf("content_type %q does not match category %q: %w", contentType, category, models.ErrValidation)
	}

	ext := path.Ext(strings.TrimSpace(req.OriginalFilename))
	objectKey := fmt.Sprintf("merchants/%s/%s/%s%s", req.OwnerID, category, uuid.NewString(), ext)

	out, err := p.presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(p.bucket),
		Key:         aws.String(objectKey),
		ContentType: aws.String(contentType),
	}, s3.WithPresignExpires(p.presignTTL))
	if err != nil {
		return nil, fmt.Errorf("presign S3 upload: %w", err)
	}

	return &PresignUploadResult{
		UploadURL: out.URL,
		ExpiresAt: time.Now().UTC().Add(p.presignTTL),
		Reference: models.MediaReference{
			StorageProvider:  "aws_s3",
			Bucket:           p.bucket,
			ObjectKey:        objectKey,
			Category:         category,
			ContentType:      contentType,
			SizeBytes:        req.SizeBytes,
			OriginalFilename: strings.TrimSpace(req.OriginalFilename),
		},
	}, nil
}

// PresignDownload generates a short-lived S3 GET URL for a stored MediaReference.
func (p *S3MediaProvider) PresignDownload(ctx context.Context, ref models.MediaReference) (string, error) {
	if !p.configured || strings.TrimSpace(ref.Bucket) == "" || strings.TrimSpace(ref.ObjectKey) == "" {
		return "", nil
	}
	out, err := p.presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(ref.Bucket),
		Key:    aws.String(ref.ObjectKey),
	}, s3.WithPresignExpires(p.presignTTL))
	if err != nil {
		return "", fmt.Errorf("presign S3 download: %w", err)
	}
	return out.URL, nil
}

// ValidateReference checks that a MediaReference satisfies the field's configured categories, MIME types, and size limits.
func (p *S3MediaProvider) ValidateReference(ref models.MediaReference, cfg models.FieldTypeConfig) error {
	if strings.TrimSpace(ref.StorageProvider) == "" || strings.TrimSpace(ref.Bucket) == "" || strings.TrimSpace(ref.ObjectKey) == "" {
		return fmt.Errorf("media reference requires storage_provider, bucket, and object_key")
	}
	category := strings.ToLower(strings.TrimSpace(ref.Category))
	contentType := strings.ToLower(strings.TrimSpace(ref.ContentType))
	if category == "" || contentType == "" {
		return fmt.Errorf("media reference requires category and content_type")
	}
	if !isCategoryCompatibleWithMime(category, contentType) {
		return fmt.Errorf("content_type %q is incompatible with media category %q", contentType, category)
	}
	if len(cfg.AcceptedCategories) > 0 && !containsFold(cfg.AcceptedCategories, category) {
		return fmt.Errorf("media category %q is not in accepted_categories", category)
	}
	if len(cfg.AcceptedMimeTypes) > 0 && !containsFold(cfg.AcceptedMimeTypes, contentType) {
		return fmt.Errorf("media content_type %q is not in accepted_mime_types", contentType)
	}
	if cfg.MaxSizeBytes != nil && ref.SizeBytes > *cfg.MaxSizeBytes {
		return fmt.Errorf("media size %d exceeds max_size_bytes %d", ref.SizeBytes, *cfg.MaxSizeBytes)
	}
	return nil
}

func isCategoryCompatibleWithMime(category, mime string) bool {
	switch category {
	case "image":
		return strings.HasPrefix(mime, "image/")
	case "video":
		return strings.HasPrefix(mime, "video/")
	case "audio":
		return strings.HasPrefix(mime, "audio/")
	case "document":
		return strings.HasPrefix(mime, "application/") || strings.HasPrefix(mime, "text/")
	default:
		return true
	}
}

func containsFold(list []string, target string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), target) {
			return true
		}
	}
	return false
}
