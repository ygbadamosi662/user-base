package http

import (
	"os"
	"strings"
)

// Config holds HTTP server settings.
type Config struct {
	Port string
}

// DefaultConfig loads HTTP configuration from environment variables.
func DefaultConfig() Config {
	port := strings.TrimSpace(os.Getenv("HTTP_PORT"))
	if port == "" {
		port = "8080"
	}
	return Config{Port: port}
}
