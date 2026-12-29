package config

import (
	"strings"
	"testing"
)

func mapLookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := values[key]
		return v, ok
	}
}

func TestLoadValidDevelopmentConfig(t *testing.T) {
	cfg, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":         "development",
		"DATABASE_URL":    "postgres://user:pass@127.0.0.1:5432/tabletap?sslmode=disable",
		"ALLOWED_ORIGINS": "http://localhost:5173",
	}))
	if err != nil {
		t.Fatalf("expected valid dev config, got error: %v", err)
	}
	if cfg.IsProduction() {
		t.Fatalf("expected non-production config")
	}
	if len(cfg.AllowedOrigins) != 1 || cfg.AllowedOrigins[0] != "http://localhost:5173" {
		t.Fatalf("unexpected allowed origins: %v", cfg.AllowedOrigins)
	}
	if strings.Contains(cfg.String(), "pass") {
		t.Fatalf("Config.String() leaked database password: %s", cfg.String())
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	_, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV": "development",
	}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected DATABASE_URL error, got: %v", err)
	}
}

func TestLoadProductionRejectsInsecureSettings(t *testing.T) {
	_, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":         "production",
		"DATABASE_URL":    "postgres://user:pass@db.internal:5432/tabletap?sslmode=disable",
		"ALLOWED_ORIGINS": "http://app.example.com",
	}))
	if err == nil {
		t.Fatalf("expected production config validation failure")
	}
	if !strings.Contains(err.Error(), "TLS") {
		t.Fatalf("expected TLS requirement error, got: %v", err)
	}
	if !strings.Contains(err.Error(), "https") {
		t.Fatalf("expected https origin requirement error, got: %v", err)
	}
}

func TestLoadProductionRequiresAllowedOrigins(t *testing.T) {
	_, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":      "production",
		"DATABASE_URL": "postgres://user:pass@db.internal:5432/tabletap?sslmode=require",
	}))
	if err == nil || !strings.Contains(err.Error(), "ALLOWED_ORIGINS") {
		t.Fatalf("expected ALLOWED_ORIGINS error, got: %v", err)
	}
}

func TestLoadRejectsWildcardOrigin(t *testing.T) {
	_, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":         "development",
		"DATABASE_URL":    "postgres://user:pass@127.0.0.1:5432/tabletap?sslmode=disable",
		"ALLOWED_ORIGINS": "*",
	}))
	if err == nil || !strings.Contains(err.Error(), "wildcard") {
		t.Fatalf("expected wildcard origin error, got: %v", err)
	}
}

func TestLoadValidProductionConfig(t *testing.T) {
	cfg, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":         "production",
		"DATABASE_URL":    "postgres://user:pass@db.internal:5432/tabletap?sslmode=verify-full",
		"ALLOWED_ORIGINS": "https://app.example.com, https://staff.example.com",
		"OTP_HMAC_SECRET": "0123456789abcdef0123456789abcdef",
		"OTP_PROVIDER":    "msg91",
	}))
	if err != nil {
		t.Fatalf("expected valid production config, got error: %v", err)
	}
	if !cfg.IsProduction() {
		t.Fatalf("expected IsProduction() to be true")
	}
	if len(cfg.AllowedOrigins) != 2 {
		t.Fatalf("expected 2 origins, got %d", len(cfg.AllowedOrigins))
	}
}

func TestLoadProductionRejectsDevOTPSettings(t *testing.T) {
	_, err := LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":         "production",
		"DATABASE_URL":    "postgres://user:pass@db.internal:5432/tabletap?sslmode=require",
		"ALLOWED_ORIGINS": "https://app.example.com",
		"OTP_PROVIDER":    "local",
	}))
	if err == nil || !strings.Contains(err.Error(), "OTP_HMAC_SECRET") || !strings.Contains(err.Error(), "OTP_PROVIDER") {
		t.Fatalf("expected OTP production validation errors, got: %v", err)
	}
}
