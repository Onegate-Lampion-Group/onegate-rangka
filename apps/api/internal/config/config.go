package config

import (
	"os"
	"strconv"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port               string
	AppOrigin          string
	CookieSecure       bool
	AppEncryptionKey   string
	SessionSecret      string
	DatabaseURL        string
	RedisURL           string
	S3URL              string
	MCPEnabled         bool
	MCPRateLimitPerMin int
}

// Load reads configuration from environment variables with sensible local defaults.
func Load() Config {
	cookieSecure, _ := strconv.ParseBool(getEnv("COOKIE_SECURE", "false"))
	mcpEnabled := true
	if raw := os.Getenv("MCP_ENABLED"); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			mcpEnabled = parsed
		}
	}
	mcpRateLimit := 120
	if raw := os.Getenv("MCP_RATE_LIMIT_PER_MIN"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			mcpRateLimit = parsed
		}
	}
	return Config{
		Port:               getEnv("PORT", "8080"),
		AppOrigin:          getEnv("APP_ORIGIN", "http://localhost:5173"),
		CookieSecure:       cookieSecure,
		AppEncryptionKey:   getEnv("APP_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		SessionSecret:      getEnv("SESSION_SECRET", "dev-session-secret-change-in-production"),
		DatabaseURL:        getEnv("DATABASE_URL", "postgres://rangka:rangka@localhost:5433/rangka?sslmode=disable"),
		RedisURL:           getEnv("REDIS_URL", "redis://localhost:6380/0"),
		S3URL:              getEnv("S3_URL", ""),
		MCPEnabled:         mcpEnabled,
		MCPRateLimitPerMin: mcpRateLimit,
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
