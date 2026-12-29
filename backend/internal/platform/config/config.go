package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

// Config holds validated runtime configuration loaded from environment variables.
type Config struct {
	AppEnv               string
	HTTPAddr             string
	LogLevel             string
	ReadTimeout          time.Duration
	WriteTimeout         time.Duration
	IdleTimeout          time.Duration
	ShutdownTimeout      time.Duration
	MaxRequestBodyBytes  int64
	AllowedOrigins       []string
	DatabaseURL          string
	DBMaxOpenConns       int
	DBMaxIdleConns       int
	DBConnMaxLifetime    time.Duration
	DBAutoMigrate        bool
	StaffSessionTTL      time.Duration
	StaffCookieName      string
	CSRFCookieName       string
	LoginRateLimitPerMin int
}

// IsProduction reports whether the service is running in production mode.
func (c Config) IsProduction() bool {
	return c.AppEnv == EnvProduction
}

// Load reads environment variables, applies safe non-secret defaults, and validates the result.
func Load() (Config, error) {
	return LoadFromLookup(os.LookupEnv)
}

// LoadFromLookup allows deterministic testing without mutating process environment variables.
func LoadFromLookup(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, fallback string) string {
		if v, ok := lookup(key); ok {
			return strings.TrimSpace(v)
		}
		return fallback
	}

	readTimeout, err := parseDuration(get("READ_TIMEOUT", "10s"), "READ_TIMEOUT")
	if err != nil {
		return Config{}, err
	}
	writeTimeout, err := parseDuration(get("WRITE_TIMEOUT", "15s"), "WRITE_TIMEOUT")
	if err != nil {
		return Config{}, err
	}
	idleTimeout, err := parseDuration(get("IDLE_TIMEOUT", "60s"), "IDLE_TIMEOUT")
	if err != nil {
		return Config{}, err
	}
	shutdownTimeout, err := parseDuration(get("SHUTDOWN_TIMEOUT", "10s"), "SHUTDOWN_TIMEOUT")
	if err != nil {
		return Config{}, err
	}
	connMaxLifetime, err := parseDuration(get("DB_CONN_MAX_LIFETIME", "30m"), "DB_CONN_MAX_LIFETIME")
	if err != nil {
		return Config{}, err
	}
	staffSessionTTL, err := parseDuration(get("STAFF_SESSION_TTL", "12h"), "STAFF_SESSION_TTL")
	if err != nil {
		return Config{}, err
	}

	maxBody, err := parseInt64(get("MAX_REQUEST_BODY_BYTES", "1048576"), "MAX_REQUEST_BODY_BYTES")
	if err != nil {
		return Config{}, err
	}
	maxOpenConns, err := parseInt(get("DB_MAX_OPEN_CONNS", "10"), "DB_MAX_OPEN_CONNS")
	if err != nil {
		return Config{}, err
	}
	maxIdleConns, err := parseInt(get("DB_MAX_IDLE_CONNS", "5"), "DB_MAX_IDLE_CONNS")
	if err != nil {
		return Config{}, err
	}
	loginRateLimit, err := parseInt(get("LOGIN_RATE_LIMIT_PER_MIN", "10"), "LOGIN_RATE_LIMIT_PER_MIN")
	if err != nil {
		return Config{}, err
	}
	autoMigrate, err := parseBool(get("DB_AUTO_MIGRATE", "false"), "DB_AUTO_MIGRATE")
	if err != nil {
		return Config{}, err
	}

	appEnv := strings.ToLower(get("APP_ENV", EnvDevelopment))
	httpAddr := get("HTTP_ADDR", ":8080")
	logLevel := strings.ToLower(get("LOG_LEVEL", "info"))
	allowedOrigins := splitCSV(get("ALLOWED_ORIGINS", ""))
	databaseURL := get("DATABASE_URL", "")
	staffCookieName := get("STAFF_COOKIE_NAME", "tabletap_staff_session")
	csrfCookieName := get("CSRF_COOKIE_NAME", "tabletap_csrf")

	cfg := Config{
		AppEnv:               appEnv,
		HTTPAddr:             httpAddr,
		LogLevel:             logLevel,
		ReadTimeout:          readTimeout,
		WriteTimeout:         writeTimeout,
		IdleTimeout:          idleTimeout,
		ShutdownTimeout:      shutdownTimeout,
		MaxRequestBodyBytes:  maxBody,
		AllowedOrigins:       allowedOrigins,
		DatabaseURL:          databaseURL,
		DBMaxOpenConns:       maxOpenConns,
		DBMaxIdleConns:       maxIdleConns,
		DBConnMaxLifetime:    connMaxLifetime,
		DBAutoMigrate:        autoMigrate,
		StaffSessionTTL:      staffSessionTTL,
		StaffCookieName:      staffCookieName,
		CSRFCookieName:       csrfCookieName,
		LoginRateLimitPerMin: loginRateLimit,
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate enforces fail-safe startup checks, with stricter rules in production.
func (c Config) Validate() error {
	var errs []error

	switch c.AppEnv {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be one of %s, %s, %s", EnvDevelopment, EnvTest, EnvProduction))
	}

	if c.HTTPAddr == "" {
		errs = append(errs, errors.New("HTTP_ADDR must not be empty"))
	}

	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, errors.New("LOG_LEVEL must be one of debug, info, warn, error"))
	}

	if c.ReadTimeout <= 0 {
		errs = append(errs, errors.New("READ_TIMEOUT must be positive"))
	}
	if c.WriteTimeout <= 0 {
		errs = append(errs, errors.New("WRITE_TIMEOUT must be positive"))
	}
	if c.IdleTimeout <= 0 {
		errs = append(errs, errors.New("IDLE_TIMEOUT must be positive"))
	}
	if c.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("SHUTDOWN_TIMEOUT must be positive"))
	}
	if c.MaxRequestBodyBytes <= 0 {
		errs = append(errs, errors.New("MAX_REQUEST_BODY_BYTES must be positive"))
	}
	if c.DBMaxOpenConns <= 0 {
		errs = append(errs, errors.New("DB_MAX_OPEN_CONNS must be positive"))
	}
	if c.DBMaxIdleConns < 0 || c.DBMaxIdleConns > c.DBMaxOpenConns {
		errs = append(errs, errors.New("DB_MAX_IDLE_CONNS must be between 0 and DB_MAX_OPEN_CONNS"))
	}
	if c.DBConnMaxLifetime <= 0 {
		errs = append(errs, errors.New("DB_CONN_MAX_LIFETIME must be positive"))
	}
	if c.StaffSessionTTL <= 0 {
		errs = append(errs, errors.New("STAFF_SESSION_TTL must be positive"))
	}
	if c.StaffCookieName == "" {
		errs = append(errs, errors.New("STAFF_COOKIE_NAME must not be empty"))
	}
	if c.CSRFCookieName == "" {
		errs = append(errs, errors.New("CSRF_COOKIE_NAME must not be empty"))
	}
	if c.LoginRateLimitPerMin <= 0 {
		errs = append(errs, errors.New("LOGIN_RATE_LIMIT_PER_MIN must be positive"))
	}

	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	} else {
		parsedDB, err := url.Parse(c.DatabaseURL)
		if err != nil || (parsedDB.Scheme != "postgres" && parsedDB.Scheme != "postgresql") || parsedDB.Host == "" {
			errs = append(errs, errors.New("DATABASE_URL must be a valid postgres:// or postgresql:// URL"))
		} else if c.IsProduction() {
			sslMode := strings.ToLower(parsedDB.Query().Get("sslmode"))
			if sslMode == "" || sslMode == "disable" || sslMode == "allow" || sslMode == "prefer" {
				errs = append(errs, errors.New("DATABASE_URL must enforce TLS (sslmode=require, verify-ca, or verify-full) in production"))
			}
		}
	}

	if c.IsProduction() && len(c.AllowedOrigins) == 0 {
		errs = append(errs, errors.New("ALLOWED_ORIGINS is required in production"))
	}

	for _, origin := range c.AllowedOrigins {
		if origin == "*" {
			errs = append(errs, errors.New("ALLOWED_ORIGINS must not contain wildcard '*'"))
			continue
		}
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			errs = append(errs, fmt.Errorf("ALLOWED_ORIGINS contains invalid origin %q", origin))
			continue
		}
		if parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			errs = append(errs, fmt.Errorf("ALLOWED_ORIGINS entry %q must not include path, query, or fragment", origin))
		}
		if c.IsProduction() && parsed.Scheme != "https" {
			errs = append(errs, fmt.Errorf("ALLOWED_ORIGINS entry %q must use https in production", origin))
		}
	}

	return errors.Join(errs...)
}

// String redacts secrets so accidental formatting never exposes DATABASE_URL credentials.
func (c Config) String() string {
	return fmt.Sprintf("Config{AppEnv:%q HTTPAddr:%q LogLevel:%q DatabaseURL:[REDACTED] AllowedOrigins:%v DBAutoMigrate:%t}",
		c.AppEnv, c.HTTPAddr, c.LogLevel, c.AllowedOrigins, c.DBAutoMigrate)
}

func parseDuration(raw, name string) (time.Duration, error) {
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid duration: %w", name, err)
	}
	return d, nil
}

func parseInt64(raw, name string) (int64, error) {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", name, err)
	}
	return v, nil
}

func parseInt(raw, name string) (int, error) {
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", name, err)
	}
	return v, nil
}

func parseBool(raw, name string) (bool, error) {
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", name, err)
	}
	return v, nil
}

func splitCSV(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
