// Package config loads the API configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds every setting the API needs at startup.
type Config struct {
	HTTPAddr       string
	DatabaseURL    string
	JWTSecret      []byte
	JWTTTL         time.Duration
	AdminEmail     string
	AdminPassword  string
	LogLevel       string
	AllowedOrigins []string
	// WebhookSecret verifies GitHub webhooks. Empty disables POST /webhooks/github.
	WebhookSecret []byte

	Engine Engine
}

// Engine holds the deployment engine settings.
type Engine struct {
	Workers         int
	WorkDir         string
	PublicHost      string
	BindIP          string
	Network         string
	ProbeViaNetwork bool
	CloneTimeout    time.Duration
	BuildTimeout    time.Duration
	HealthTimeout   time.Duration
	AppMemoryMB     int64
	AppCPUs         float64
	AppPidsLimit    int64
	BuildMemoryMB   int64
	BuildCPUs       float64
	MaxContextMB    int64
}

// minSecretLen is the minimum JWT secret length, in bytes, for HS256.
const minSecretLen = 32

// minWebhookSecretLen is the minimum webhook secret length, in bytes.
const minWebhookSecretLen = 20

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
	var errs []error
	dur := func(key, def string) time.Duration {
		d, err := time.ParseDuration(get(key, def))
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s: invalid duration %q", key, get(key, def)))
		}
		return d
	}
	integer := func(key string, def, lo, hi int64) int64 {
		n, err := strconv.ParseInt(get(key, strconv.FormatInt(def, 10)), 10, 64)
		if err != nil || n < lo || n > hi {
			errs = append(errs, fmt.Errorf("%s: must be an integer between %d and %d", key, lo, hi))
		}
		return n
	}
	float := func(key string, def, lo, hi float64) float64 {
		f, err := strconv.ParseFloat(get(key, strconv.FormatFloat(def, 'f', -1, 64)), 64)
		if err != nil || f < lo || f > hi {
			errs = append(errs, fmt.Errorf("%s: must be a number between %g and %g", key, lo, hi))
		}
		return f
	}

	cfg := Config{
		HTTPAddr:      get("HTTP_ADDR", ":8080"),
		DatabaseURL:   get("DATABASE_URL", ""),
		JWTSecret:     []byte(get("JWT_SECRET", "")),
		JWTTTL:        dur("JWT_TTL", "12h"),
		AdminEmail:    strings.ToLower(get("ADMIN_EMAIL", "")),
		AdminPassword: getenv("ADMIN_PASSWORD"),
		LogLevel:      get("LOG_LEVEL", "info"),
		WebhookSecret: []byte(get("GITHUB_WEBHOOK_SECRET", "")),
		Engine: Engine{
			Workers:         int(integer("DEPLOY_WORKERS", 2, 1, 32)),
			WorkDir:         get("DEPLOY_WORK_DIR", filepath.Join(os.TempDir(), "deployhub")),
			PublicHost:      get("APPS_PUBLIC_HOST", "localhost"),
			BindIP:          get("APPS_BIND_IP", "127.0.0.1"),
			Network:         get("APPS_NETWORK", "deployhub-apps"),
			ProbeViaNetwork: get("PROBE_VIA_NETWORK", "false") == "true",
			CloneTimeout:    dur("CLONE_TIMEOUT", "2m"),
			BuildTimeout:    dur("BUILD_TIMEOUT", "10m"),
			HealthTimeout:   dur("HEALTH_TIMEOUT", "60s"),
			AppMemoryMB:     integer("APP_MEMORY_MB", 512, 16, 1<<20),
			AppCPUs:         float("APP_CPUS", 1, 0.01, 1024),
			AppPidsLimit:    integer("APP_PIDS_LIMIT", 256, 16, 1<<22),
			BuildMemoryMB:   integer("BUILD_MEMORY_MB", 2048, 64, 1<<20),
			BuildCPUs:       float("BUILD_CPUS", 2, 0.01, 1024),
			MaxContextMB:    integer("MAX_CONTEXT_MB", 500, 1, 1<<20),
		},
	}
	for _, o := range strings.Split(getenv("ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
		}
	}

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
	if n := len(cfg.WebhookSecret); n > 0 && n < minWebhookSecretLen {
		errs = append(errs, fmt.Errorf("GITHUB_WEBHOOK_SECRET must be at least %d bytes", minWebhookSecretLen))
	}
	if _, err := netip.ParseAddr(cfg.Engine.BindIP); err != nil {
		errs = append(errs, fmt.Errorf("APPS_BIND_IP: %w", err))
	}
	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
