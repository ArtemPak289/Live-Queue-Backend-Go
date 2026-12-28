package config

import (
	"log"
	"os"
	"strconv"
)

type Config struct {
	Port                       string
	DatabaseURL                string
	RedisURL                   string
	JWTSecret                  string
	NoShowMinutes              int
	CallTimeoutIntervalSeconds int
}

func Load() Config {
	return Config{
		Port:                       getEnv("PORT", "8080"),
		DatabaseURL:                getEnv("DATABASE_URL", "postgres://queue:queue@localhost:5432/queue?sslmode=disable"),
		RedisURL:                   getEnv("REDIS_URL", "redis://localhost:6379/0"),
		JWTSecret:                  os.Getenv("JWT_SECRET"),
		NoShowMinutes:              getEnvInt("NO_SHOW_MINUTES", 15),
		CallTimeoutIntervalSeconds: getEnvInt("CALL_TIMEOUT_CHECK_INTERVAL_SECONDS", 60),
	}
}

func MustLoad() Config {
	cfg := Load()
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	if cfg.JWTSecret == "" {
		log.Fatal("JWT_SECRET is required")
	}
	return cfg
}

func getEnv(key, def string) string {
	val := os.Getenv(key)
	if val == "" {
		return def
	}
	return val
}

func getEnvInt(key string, def int) int {
	val := os.Getenv(key)
	if val == "" {
		return def
	}
	parsed, err := strconv.Atoi(val)
	if err != nil || parsed <= 0 {
		return def
	}
	return parsed
}
