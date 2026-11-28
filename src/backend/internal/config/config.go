package config

import (
	"errors"
	"os"
)

// Config holds all settings read from environment variables.
type Config struct {
	Env            string
	Port           string
	DatabaseURL    string
	RedisAddr      string
	RedisPassword  string
	MigrationsPath string
	RunMigrations  bool
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	cfg := Config{
		Env:            get("APP_ENV", "development"),
		Port:           get("PORT", "8080"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		RedisAddr:      get("REDIS_ADDR", "localhost:6379"),
		RedisPassword:  os.Getenv("REDIS_PASSWORD"),
		MigrationsPath: get("MIGRATIONS_PATH", "migrations"),
		RunMigrations:  get("RUN_MIGRATIONS", "true") == "true",
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	return cfg, nil
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
