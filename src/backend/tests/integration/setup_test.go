package integration

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/repository/postgres"
)

func testPool(t *testing.T) *pgxpool.Pool {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()

	require.NoError(t, postgres.RunMigrations(url, "../../migrations"))

	pool, err := postgres.NewPool(ctx, url)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	_, err = pool.Exec(ctx,
		"TRUNCATE product_images, product_variants, products, categories, refresh_tokens, users, coupons CASCADE")
	require.NoError(t, err)
	return pool
}
