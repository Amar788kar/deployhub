package config

import (
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoad(t *testing.T) {
	base := map[string]string{
		"DATABASE_URL": "postgres://u:p@localhost/db",
		"JWT_SECRET":   strings.Repeat("s", 32),
	}
	cfg, err := load(env(base))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.JWTTTL != 12*time.Hour || len(cfg.WebhookSecret) != 0 {
		t.Fatalf("defaults: %+v", cfg)
	}

	for name, over := range map[string]map[string]string{
		"short secret":   {"JWT_SECRET": "short"},
		"no db":          {"DATABASE_URL": ""},
		"bad ttl":        {"JWT_TTL": "forever"},
		"email only":     {"ADMIN_EMAIL": "a@b.c"},
		"short password": {"ADMIN_EMAIL": "a@b.c", "ADMIN_PASSWORD": "short"},
		"short webhook":  {"GITHUB_WEBHOOK_SECRET": "tooshort"},
	} {
		t.Run(name, func(t *testing.T) {
			m := map[string]string{}
			for k, v := range base {
				m[k] = v
			}
			for k, v := range over {
				m[k] = v
			}
			if _, err := load(env(m)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestWebhookSecret(t *testing.T) {
	cfg, err := load(env(map[string]string{
		"DATABASE_URL":          "postgres://u:p@localhost/db",
		"JWT_SECRET":            strings.Repeat("s", 32),
		"GITHUB_WEBHOOK_SECRET": strings.Repeat("w", 20),
	}))
	if err != nil || string(cfg.WebhookSecret) != strings.Repeat("w", 20) {
		t.Fatalf("cfg=%q err=%v", cfg.WebhookSecret, err)
	}
}
