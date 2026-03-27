package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port          string
	PostgresDSN   string
	ClickhouseDSN string
	RedisURL      string
	SecretKey     string
	BaseURL       string
	// SMTP for alert notifications
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
}

func Load() *Config {
	return &Config{
		Port:          getEnv("PORT", "4433"),
		PostgresDSN:   getEnv("POSTGRES_DSN", "postgres://logwatch:secret@localhost/logwatch"),
		ClickhouseDSN: getEnv("CLICKHOUSE_DSN", "clickhouse://localhost:9000/logwatch"),
		RedisURL:      getEnv("REDIS_URL", "redis://localhost:6379"),
		SecretKey:     getEnv("SECRET_KEY", "change-me-in-production"),
		BaseURL:       getEnv("BASE_URL", "http://localhost:4433"),
		SMTPHost:      getEnv("SMTP_HOST", ""),
		SMTPPort:      getEnvInt("SMTP_PORT", 587),
		SMTPUser:      getEnv("SMTP_USER", ""),
		SMTPPassword:  getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:      getEnv("SMTP_FROM", "alerts@logwatch.local"),
	}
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
