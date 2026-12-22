package unit

import (
	"testing"
	"strings"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/config"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func clearOptionalEnv(t *testing.T) {
	for _, k := range []string{
		"PORT", "RUN_MIGRATIONS", "ACCESS_TOKEN_TTL", "REFRESH_TOKEN_TTL",
		"LOGIN_WINDOW", "LOGIN_MAX_ATTEMPTS", "UPLOAD_DIR", "UPLOAD_MAX_BYTES", "CORS_ALLOWED_ORIGINS", "GUEST_CART_TTL",
	} {
		t.Setenv(k, "")
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	clearOptionalEnv(t)
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", testSecret)

	_, err := config.Load()

	require.Error(t, err)
}

func TestLoadRequiresStrongJWTSecret(t *testing.T) {
	clearOptionalEnv(t)
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("JWT_SECRET", "too-short")

	_, err := config.Load()

	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "JWT_SECRET"))
}

func TestLoadUsesDefaults(t *testing.T) {
	clearOptionalEnv(t)
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("JWT_SECRET", testSecret)

	cfg, err := config.Load()

	require.NoError(t, err)
	assert.Equal(t, "8080", cfg.Port)
	assert.Equal(t, "migrations", cfg.MigrationsPath)
	assert.True(t, cfg.RunMigrations)
	assert.Equal(t, 15*time.Minute, cfg.AccessTokenTTL)
	assert.Equal(t, 720*time.Hour, cfg.RefreshTokenTTL)
	assert.Equal(t, 5, cfg.LoginMaxAttempts)
	assert.Equal(t, "uploads", cfg.UploadDir)
	assert.Equal(t, int64(5<<20), cfg.UploadMaxBytes)
	assert.Contains(t, cfg.CORSAllowedOrigins, "http://localhost:3000")
	assert.Equal(t, 336*time.Hour, cfg.GuestCartTTL)
}

func TestCORSOriginsAreSplitAndTrimmed(t *testing.T) {
	clearOptionalEnv(t)
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("JWT_SECRET", testSecret)
	t.Setenv("CORS_ALLOWED_ORIGINS", " https://elora.example , ,http://localhost:4200 ")

	cfg, err := config.Load()

	require.NoError(t, err)
	assert.Equal(t, []string{"https://elora.example", "http://localhost:4200"}, cfg.CORSAllowedOrigins)
}

func TestLoadRejectsBadDuration(t *testing.T) {
	clearOptionalEnv(t)
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("JWT_SECRET", testSecret)
	t.Setenv("ACCESS_TOKEN_TTL", "abc")

	_, err := config.Load()

	require.Error(t, err)
}