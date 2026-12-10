package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv             string
	AppPort            string
	CORSAllowedOrigins []string
	DB                 DBConfig
	Redis              RedisConfig
	JWT                JWTConfig
	BcryptCost         int
	RateLimitLogin     int
	RateLimitWindow    time.Duration
	Discord            DiscordConfig
}

type DiscordConfig struct {
	Enabled               bool
	WebhookURL            string
	SlowEndpointThreshold time.Duration
	SlowQueryThreshold    time.Duration
	Cooldown              time.Duration
}

type DBConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Name     string
	SSLMode  string
	URL      string
}

type RedisConfig struct {
	Host     string
	Port     int
	Password string
	DB       int
	URL      string
}

type JWTConfig struct {
	Secret        string
	AccessExpiry  time.Duration
	RefreshExpiry time.Duration
}

func Load() (*Config, error) {
	loadDotEnv(".env")
	env := getEnv("APP_ENV", "development")

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		if env == "production" || env == "staging" {
			return nil, fmt.Errorf("JWT_SECRET must be set in %s environment", env)
		}
		// #nosec G101 -- dev-only fallback; production/staging require JWT_SECRET env var
		jwtSecret = "dev-only-insecure-secret-do-not-use-in-prod-32bytes"
	}
	if (env == "production" || env == "staging") && len(jwtSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters in %s", env)
	}

	originsRaw := getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000")
	origins := strings.Split(originsRaw, ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}

	cfg := &Config{
		AppEnv:             env,
		AppPort:            getEnv("APP_PORT", "8080"),
		CORSAllowedOrigins: origins,
		DB: DBConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnvInt("DB_PORT", 5432),
			User:     getEnv("DB_USER", "hokben"),
			Password: getEnv("DB_PASSWORD", "hokben_secret_change_me"),
			Name:     getEnv("DB_NAME", "hokben_tx_db"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
			URL:      os.Getenv("DATABASE_URL"),
		},
		Redis: RedisConfig{
			Host:     getEnv("REDIS_HOST", "localhost"),
			Port:     getEnvInt("REDIS_PORT", 6379),
			Password: os.Getenv("REDIS_PASSWORD"),
			DB:       getEnvInt("REDIS_DB", 0),
			URL:      os.Getenv("REDIS_URL"),
		},
		JWT: JWTConfig{
			Secret:        jwtSecret,
			AccessExpiry:  getEnvDuration("JWT_ACCESS_EXPIRY", 15*time.Minute),
			RefreshExpiry: getEnvDuration("JWT_REFRESH_EXPIRY", 7*24*time.Hour),
		},
		BcryptCost:      getEnvInt("BCRYPT_COST", 12),
		RateLimitLogin:  getEnvInt("RATE_LIMIT_LOGIN", 5),
		RateLimitWindow: getEnvDuration("RATE_LIMIT_WINDOW", time.Minute),
		Discord: DiscordConfig{
			Enabled:               os.Getenv("DISCORD_ENABLED") == "true" && os.Getenv("DISCORD_WEBHOOK_URL") != "",
			WebhookURL:            os.Getenv("DISCORD_WEBHOOK_URL"),
			SlowEndpointThreshold: getEnvDuration("DISCORD_SLOW_ENDPOINT_THRESHOLD", 2*time.Second),
			SlowQueryThreshold:    getEnvDuration("DISCORD_SLOW_QUERY_THRESHOLD", 500*time.Millisecond),
			Cooldown:              getEnvDuration("DISCORD_ALERT_COOLDOWN", 30*time.Second),
		},
	}

	return cfg, nil
}

func (d DBConfig) DSN() string {
	if d.URL != "" {
		return d.URL
	}
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s TimeZone=UTC",
		d.Host, d.Port, d.User, d.Password, d.Name, d.SSLMode,
	)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

func loadDotEnv(path string) {
	// #nosec G304 -- reads local .env file path provided by caller
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}
