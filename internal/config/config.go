package config

import (
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds runtime configuration for UserBase.
type Config struct {
	HTTPPort           string
	TOTPEncryptionKey  []byte
	AuthTokenTTL       time.Duration
	AWSRegion          string
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	S3Bucket           string
	S3Endpoint         string
	S3PresignTTL       time.Duration
}

// Load reads configuration from .env (if present) and environment variables.
func Load() (Config, error) {
	_ = godotenv.Load(".env")

	httpPort := strings.TrimSpace(os.Getenv("HTTP_PORT"))
	if httpPort == "" {
		httpPort = "8080"
	}

	keyHex := strings.TrimSpace(os.Getenv("TOTP_ENCRYPTION_KEY"))
	var totpKey []byte
	if keyHex == "" {
		// Deterministic dev-only fallback when unset; production should always set TOTP_ENCRYPTION_KEY.
		totpKey = []byte("userbase-dev-totp-key-32-bytes!!")
	} else {
		decoded, err := hex.DecodeString(keyHex)
		if err != nil {
			return Config{}, fmt.Errorf("decode TOTP_ENCRYPTION_KEY hex: %w", err)
		}
		if len(decoded) != 32 {
			return Config{}, fmt.Errorf("TOTP_ENCRYPTION_KEY must be 32 bytes (64 hex chars), got %d bytes", len(decoded))
		}
		totpKey = decoded
	}

	tokenTTLHours := 720
	if raw := strings.TrimSpace(os.Getenv("AUTH_TOKEN_TTL_HOURS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("invalid AUTH_TOKEN_TTL_HOURS %q", raw)
		}
		tokenTTLHours = parsed
	}

	presignTTLSecs := 900
	if raw := strings.TrimSpace(os.Getenv("S3_PRESIGN_TTL_SECONDS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("invalid S3_PRESIGN_TTL_SECONDS %q", raw)
		}
		presignTTLSecs = parsed
	}

	region := strings.TrimSpace(os.Getenv("AWS_REGION"))
	if region == "" {
		region = "us-east-1"
	}

	return Config{
		HTTPPort:           httpPort,
		TOTPEncryptionKey:  totpKey,
		AuthTokenTTL:       time.Duration(tokenTTLHours) * time.Hour,
		AWSRegion:          region,
		AWSAccessKeyID:     strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		AWSSecretAccessKey: strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		S3Bucket:           strings.TrimSpace(os.Getenv("S3_BUCKET")),
		S3Endpoint:         strings.TrimSpace(os.Getenv("S3_ENDPOINT")),
		S3PresignTTL:       time.Duration(presignTTLSecs) * time.Second,
	}, nil
}
