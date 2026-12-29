// Package config loads the API configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Config holds every setting the API needs at startup.
type Config struct {
	HTTPAddr      string
	DatabaseURL   string
	JWTSecret     []byte
	JWTTTL        time.Duration
	AdminEmail    string
	AdminPassword string
	LogLevel      string
}

// minSecretLen is the minimum JWT secret length, in bytes, for HS256.
const minSecretLen = 32

// Load reads the configuration from the environment and validates it.
func Load() (Config, error) {
	return load(os.Getenv)
}

func load(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}

	cfg := Config{
		HTTPAddr:      get("HTTP_ADDR", ":8080"),
		DatabaseURL:   get("DATABASE_URL", ""),
		JWTSecret:     []byte(get("JWT_SECRET", "")),
		AdminEmail:    strings.ToLower(get("ADMIN_EMAIL", "")),
		AdminPassword: getenv("ADMIN_PASSWORD"),
		LogLevel:      get("LOG_LEVEL", "info"),
	}

	ttl, err := time.ParseDuration(get("JWT_TTL", "12h"))
	if err != nil || ttl <= 0 {
		return Config{}, fmt.Errorf("JWT_TTL: invalid duration %q", get("JWT_TTL", "12h"))
	}
	cfg.JWTTTL = ttl

	var errs []error
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if len(cfg.JWTSecret) < minSecretLen {
		errs = append(errs, fmt.Errorf("JWT_SECRET must be at least %d bytes", minSecretLen))
	}
	if (cfg.AdminEmail == "") != (cfg.AdminPassword == "") {
		errs = append(errs, errors.New("ADMIN_EMAIL and ADMIN_PASSWORD must be set together"))
	}
	if cfg.AdminPassword != "" && len(cfg.AdminPassword) < 12 {
		errs = append(errs, errors.New("ADMIN_PASSWORD must be at least 12 characters"))
	}
	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
