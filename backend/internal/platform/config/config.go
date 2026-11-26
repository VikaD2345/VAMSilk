package config

import (
	"fmt"
	"os"
	"strings"
)

func String(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// JWTSecret returns the HMAC key. A local default keeps `go run` usable;
// production must set a long unique secret or the process refuses to start.
func JWTSecret() ([]byte, error) {
	value := os.Getenv("JWT_SECRET")
	if value == "" {
		value = "local-development-only-change-before-publishing"
	}
	if os.Getenv("APP_ENV") == "production" {
		if len(value) < 32 || strings.Contains(value, "local-development") || strings.Contains(value, "change-this-secret") {
			return nil, fmt.Errorf("JWT_SECRET must be a unique random value of at least 32 characters when APP_ENV=production")
		}
	}
	return []byte(value), nil
}

func Require(key string) (string, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return value, nil
}
