package cache

import (
	"context"
	"sort"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const maxLineQuantity = 100

const (
	// KEYS[1] cart key. ARGV: variant id, quantity to add, max quantity, max lines, ttl seconds.
	// Returns the new quantity, or -1 when a new line would exceed the maximum number of lines.
	guestCartAddScript = `
local current = redis.call('HGET', KEYS[1], ARGV[1])
if not current then
	if redis.call('HLEN', KEYS[1]) >= tonumber(ARGV[4]) then
		return -1
	end
	current = 0
end
local total = math.min(tonumber(current) + tonumber(ARGV[2]), tonumber(ARGV[3]))
redis.call('HSET', KEYS[1], ARGV[1], total)
redis.call('EXPIRE', KEYS[1], tonumber(ARGV[5]))
return total
`

	// KEYS[1] cart key. ARGV: variant id, quantity, ttl seconds.
	// Returns 1 when the quantity was replaced, 0 when the variant is not in the cart.
	guestCartSetScript = `
if redis.call('HEXISTS', KEYS[1], ARGV[1]) == 0 then
	return 0
end
redis.call('HSET', KEYS[1], ARGV[1], tonumber(ARGV[2]))
redis.call('EXPIRE', KEYS[1], tonumber(ARGV[3]))
return 1
`
)

var (
	addScript = redis.NewScript(guestCartAddScript)
	setScript = redis.NewScript(guestCartSetScript)
)

var _ repository.GuestCartRepository = (*GuestCartStore)(nil)

type GuestCartStore struct {
	rdb      *redis.Client
	ttl      time.Duration
	maxLines int
}

// NewGuestCartStore keeps carts for ttl after their last change, with at most maxLines different variants each.
func NewGuestCartStore(rdb *redis.Client, ttl time.Duration, maxLines int) *GuestCartStore {
	return &GuestCartStore{rdb: rdb, ttl: ttl, maxLines: maxLines}
}

func guestCartKey(token string) string { return "cart:guest:" + token }

func (s *GuestCartStore) ttlSeconds() int { return int(s.ttl.Seconds()) }

func (s *GuestCartStore) Get(ctx context.Context, token string) ([]domain.CartLine, error) {
	values, err := s.rdb.HGetAll(ctx, guestCartKey(token)).Result()
	if err != nil {
		return nil, err
	}
	lines := make([]domain.CartLine, 0, len(values))
	for variantID, raw := range values {
		qty, err := strconv.Atoi(raw)
		if err != nil || qty < 1 {
			continue
		}
		lines = append(lines, domain.CartLine{VariantID: variantID, Quantity: qty})
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].VariantID < lines[j].VariantID })
	return lines, nil
}

func (s *GuestCartStore) Add(ctx context.Context, token, variantID string, quantity int) error {
	n, err := addScript.Run(ctx, s.rdb, []string{guestCartKey(token)},
		variantID, quantity, maxLineQuantity, s.maxLines, s.ttlSeconds()).Int()
	if err != nil {
		return err
	}
	if n < 0 {
		return domain.ErrCartFull
	}
	return nil
}

func (s *GuestCartStore) Set(ctx context.Context, token, variantID string, quantity int) error {
	ok, err := setScript.Run(ctx, s.rdb, []string{guestCartKey(token)}, variantID, quantity, s.ttlSeconds()).Int()
	if err != nil {
		return err
	}
	if ok == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *GuestCartStore) Remove(ctx context.Context, token, variantID string) error {
	n, err := s.rdb.HDel(ctx, guestCartKey(token), variantID).Result()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *GuestCartStore) Clear(ctx context.Context, token string) error {
	return s.rdb.Del(ctx, guestCartKey(token)).Err()
}
