package integration

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/cache"
	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// guestStore connects to the Redis in TEST_REDIS_ADDR (for example localhost:6379) and gives every
// test its own cart token. The tests are skipped when the variable is not set.
func guestStore(t *testing.T, maxLines int) (*cache.GuestCartStore, *redis.Client, string) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR is not set")
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = rdb.Close() })
	require.NoError(t, rdb.Ping(context.Background()).Err())

	token := fmt.Sprintf("test-%d", time.Now().UnixNano())
	t.Cleanup(func() { rdb.Del(context.Background(), "cart:guest:"+token) })
	return cache.NewGuestCartStore(rdb, time.Hour, maxLines), rdb, token
}

func TestGuestCartAddSumsAndCapsAtHundred(t *testing.T) {
	ctx := context.Background()
	store, _, token := guestStore(t, 50)

	require.NoError(t, store.Add(ctx, token, "variant-a", 2))
	require.NoError(t, store.Add(ctx, token, "variant-a", 3))
	lines, err := store.Get(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, []domain.CartLine{{VariantID: "variant-a", Quantity: 5}}, lines)

	require.NoError(t, store.Add(ctx, token, "variant-a", 500))
	lines, err = store.Get(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, 100, lines[0].Quantity)
}

func TestGuestCartHasAMaximumNumberOfLines(t *testing.T) {
	ctx := context.Background()
	store, _, token := guestStore(t, 2)
	require.NoError(t, store.Add(ctx, token, "variant-a", 1))
	require.NoError(t, store.Add(ctx, token, "variant-b", 1))

	require.ErrorIs(t, store.Add(ctx, token, "variant-c", 1), domain.ErrCartFull)
	require.NoError(t, store.Add(ctx, token, "variant-a", 1), "a line that already exists can still grow")

	lines, err := store.Get(ctx, token)
	require.NoError(t, err)
	assert.Len(t, lines, 2)
}

func TestGuestCartSetAndRemove(t *testing.T) {
	ctx := context.Background()
	store, _, token := guestStore(t, 50)
	require.NoError(t, store.Add(ctx, token, "variant-a", 1))

	require.NoError(t, store.Set(ctx, token, "variant-a", 7))
	require.ErrorIs(t, store.Set(ctx, token, "variant-b", 7), domain.ErrNotFound)
	lines, err := store.Get(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, 7, lines[0].Quantity)

	require.NoError(t, store.Remove(ctx, token, "variant-a"))
	require.ErrorIs(t, store.Remove(ctx, token, "variant-a"), domain.ErrNotFound)
}

func TestGuestCartClearAndEmptyGet(t *testing.T) {
	ctx := context.Background()
	store, _, token := guestStore(t, 50)
	require.NoError(t, store.Add(ctx, token, "variant-a", 1))

	require.NoError(t, store.Clear(ctx, token))
	lines, err := store.Get(ctx, token)
	require.NoError(t, err)
	assert.NotNil(t, lines)
	assert.Empty(t, lines)
}

func TestGuestCartExpiresAfterItsLastChange(t *testing.T) {
	ctx := context.Background()
	store, rdb, token := guestStore(t, 50)

	require.NoError(t, store.Add(ctx, token, "variant-a", 1))
	ttl, err := rdb.TTL(ctx, "cart:guest:"+token).Result()
	require.NoError(t, err)
	assert.Greater(t, ttl, 59*time.Minute)
	assert.LessOrEqual(t, ttl, time.Hour)

	require.NoError(t, rdb.Expire(ctx, "cart:guest:"+token, 10*time.Second).Err())
	require.NoError(t, store.Set(ctx, token, "variant-a", 2))
	ttl, err = rdb.TTL(ctx, "cart:guest:"+token).Result()
	require.NoError(t, err)
	assert.Greater(t, ttl, 59*time.Minute, "a change gives the cart a fresh lifetime")
}

func TestGuestCartIgnoresBrokenValues(t *testing.T) {
	ctx := context.Background()
	store, rdb, token := guestStore(t, 50)
	require.NoError(t, store.Add(ctx, token, "variant-a", 2))
	require.NoError(t, rdb.HSet(ctx, "cart:guest:"+token, "variant-b", "not a number", "variant-c", "0").Err())

	lines, err := store.Get(ctx, token)

	require.NoError(t, err)
	assert.Equal(t, []domain.CartLine{{VariantID: "variant-a", Quantity: 2}}, lines)
}
