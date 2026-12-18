package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

func limit(n int) *int { return &n }

func newCoupon(code string) *domain.Coupon {
	return &domain.Coupon{
		Code: code, Type: domain.CouponPercent, Value: 10, MinPurchase: 500000,
		UsageLimit: limit(2), Active: true,
	}
}

func TestCouponCreateAndFindIgnoreCase(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	c := newCoupon("SPRING10")

	require.NoError(t, s.coupons.Create(ctx, c))
	assert.NotEmpty(t, c.ID)
	assert.Equal(t, 0, c.UsedCount)

	byCode, err := s.coupons.FindByCode(ctx, "spRING10")
	require.NoError(t, err)
	assert.Equal(t, c.ID, byCode.ID)
	assert.Equal(t, domain.CouponPercent, byCode.Type)
	assert.Equal(t, int64(500000), byCode.MinPurchase)
	require.NotNil(t, byCode.UsageLimit)
	assert.Equal(t, 2, *byCode.UsageLimit)
	assert.Nil(t, byCode.ExpiresAt)

	_, err = s.coupons.FindByCode(ctx, "NOPE")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestCouponCodeMustBeUniqueIgnoringCase(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	require.NoError(t, s.coupons.Create(ctx, newCoupon("SPRING10")))

	err := s.coupons.Create(ctx, newCoupon("spring10"))

	require.ErrorIs(t, err, domain.ErrCouponCodeTaken)
}

func TestCouponUsageStopsAtTheLimit(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	c := newCoupon("SPRING10")
	require.NoError(t, s.coupons.Create(ctx, c))

	for i := 0; i < 2; i++ {
		ok, err := s.coupons.IncrementUsage(ctx, c.ID)
		require.NoError(t, err)
		assert.True(t, ok)
	}
	ok, err := s.coupons.IncrementUsage(ctx, c.ID)
	require.NoError(t, err)
	assert.False(t, ok, "the limit of 2 is reached")

	require.NoError(t, s.coupons.DecrementUsage(ctx, c.ID))
	ok, err = s.coupons.IncrementUsage(ctx, c.ID)
	require.NoError(t, err)
	assert.True(t, ok)

	got, err := s.coupons.FindByID(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, got.UsedCount)
}

func TestInactiveCouponCannotBeUsed(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	c := newCoupon("SPRING10")
	c.Active = false
	require.NoError(t, s.coupons.Create(ctx, c))

	ok, err := s.coupons.IncrementUsage(ctx, c.ID)

	require.NoError(t, err)
	assert.False(t, ok)
}

func TestCouponUpdateListAndSoftDelete(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	c := newCoupon("SPRING10")
	require.NoError(t, s.coupons.Create(ctx, c))
	expires := time.Now().Add(24 * time.Hour)

	c.Code = "SPRING20"
	c.Type = domain.CouponFixed
	c.Value = 50000
	c.ExpiresAt = &expires
	c.UsageLimit = nil
	require.NoError(t, s.coupons.Update(ctx, c))

	got, err := s.coupons.FindByID(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, "SPRING20", got.Code)
	assert.Equal(t, domain.CouponFixed, got.Type)
	assert.Nil(t, got.UsageLimit)
	require.NotNil(t, got.ExpiresAt)

	list, err := s.coupons.List(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 1)

	require.NoError(t, s.coupons.SoftDelete(ctx, c.ID))
	require.ErrorIs(t, s.coupons.SoftDelete(ctx, c.ID), domain.ErrNotFound)
	_, err = s.coupons.FindByCode(ctx, "SPRING20")
	require.ErrorIs(t, err, domain.ErrNotFound)

	// The code can be used again after deleting.
	require.NoError(t, s.coupons.Create(ctx, newCoupon("SPRING20")))
}

func TestCouponUpdateRejectsLimitBelowUsage(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	c := newCoupon("SPRING10")
	require.NoError(t, s.coupons.Create(ctx, c))
	_, err := s.coupons.IncrementUsage(ctx, c.ID)
	require.NoError(t, err)
	_, err = s.coupons.IncrementUsage(ctx, c.ID)
	require.NoError(t, err)

	c.UsageLimit = limit(1)

	require.Error(t, s.coupons.Update(ctx, c))
}
