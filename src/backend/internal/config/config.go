package config

import (
	"errors"
	"os"
	"fmt"
	"time"
	"strconv"
	"strings"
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

	JWTSecret       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	BcryptCost      int

	LoginMaxAttempts int
	LoginWindow      time.Duration

	UploadDir      string
	UploadMaxBytes int64

	CORSAllowedOrigins []string

	GuestCartTTL time.Duration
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
		JWTSecret:      os.Getenv("JWT_SECRET"),
		BcryptCost:     12,
		UploadDir:      get("UPLOAD_DIR", "uploads"),
		CORSAllowedOrigins: splitList(get("CORS_ALLOWED_ORIGINS",
			"http://localhost:3000,http://localhost:4200,http://localhost:5173")),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET is required and must be at least 32 characters")
	}

	var err error
	if cfg.AccessTokenTTL, err = getDuration("ACCESS_TOKEN_TTL", 15*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.RefreshTokenTTL, err = getDuration("REFRESH_TOKEN_TTL", 720*time.Hour); err != nil {
		return Config{}, err
	}
	if cfg.LoginWindow, err = getDuration("LOGIN_WINDOW", 15*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.LoginMaxAttempts, err = getInt("LOGIN_MAX_ATTEMPTS", 5); err != nil {
		return Config{}, err
	}
	maxBytes, err := getInt("UPLOAD_MAX_BYTES", 5<<20)
	if err != nil {
		return Config{}, err
	}
	cfg.UploadMaxBytes = int64(maxBytes)
	if cfg.GuestCartTTL, err = getDuration("GUEST_CART_TTL", 336*time.Hour); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func splitList(s string) []string {
	out := []string{}
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 15m or 720h", key)
	}
	return d, nil
}

func getInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive number", key)
	}
	return n, nil
}

