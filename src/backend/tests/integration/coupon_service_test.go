package integration

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

type noLimit struct{}

func (noLimit) Blocked(context.Context, string) (bool, error) { return false, nil }
func (noLimit) RecordFailure(context.Context, string) error   { return nil }
func (noLimit) Reset(context.Context, string) error           { return nil }

func (s *shop) couponService() *usecase.CouponService {
	return usecase.NewCouponService(s.coupons, noLimit{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func springCoupon() usecase.CouponInput {
	return usecase.CouponInput{Code: "spring-10", Type: domain.CouponPercent, Value: 10, MinPurchase: 500000}
}

func TestCouponServiceCreateUpdateListAndDelete(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	svc := s.couponService()

	created, err := svc.Create(ctx, springCoupon())
	require.NoError(t, err)
	assert.Equal(t, "SPRING-10", created.Code)
	assert.True(t, created.Active)

	_, err = svc.Create(ctx, usecase.CouponInput{Code: "Spring-10", Type: domain.CouponFixed, Value: 1000})
	require.ErrorIs(t, err, domain.ErrCouponCodeTaken)

	in := springCoupon()
	in.Value = 25
	updated, err := svc.Update(ctx, created.ID, in)
	require.NoError(t, err)
	assert.Equal(t, int64(25), updated.Value)

	list, err := svc.List(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 1)

	require.NoError(t, svc.Delete(ctx, created.ID))
	_, err = svc.Get(ctx, created.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = svc.Create(ctx, springCoupon())
	require.NoError(t, err, "the code can be used again after deleting")
}

func TestCouponServiceRefusesALimitBelowTheUsesSoFar(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	svc := s.couponService()
	in := springCoupon()
	in.UsageLimit = limit(5)
	created, err := svc.Create(ctx, in)
	require.NoError(t, err)
	for i := 0; i < 3; i++ {
		ok, err := s.coupons.IncrementUsage(ctx, created.ID)
		require.NoError(t, err)
		require.True(t, ok)
	}

	in.UsageLimit = limit(2)
	_, err = svc.Update(ctx, created.ID, in)

	var invalid *domain.ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.Contains(t, invalid.Fields, "usageLimit")
}

func TestCouponServiceKeepsTheUsesAndTheSwitchOnUpdate(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	svc := s.couponService()
	off := false
	in := springCoupon()
	in.Active = &off
	created, err := svc.Create(ctx, in)
	require.NoError(t, err)
	require.False(t, created.Active)

	in.Active = nil
	expires := time.Now().Add(48 * time.Hour)
	in.ExpiresAt = &expires
	updated, err := svc.Update(ctx, created.ID, in)

	require.NoError(t, err)
	assert.False(t, updated.Active)
	require.NotNil(t, updated.ExpiresAt)
}

func TestCouponServiceValidateAgainstARealCoupon(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	svc := s.couponService()
	_, err := svc.Create(ctx, springCoupon())
	require.NoError(t, err)

	preview, err := svc.Validate(ctx, "spring-10", 2000000, "1.2.3.4")
	require.NoError(t, err)
	assert.Equal(t, int64(200000), preview.Discount)
	assert.Equal(t, int64(1800000), preview.Total)

	_, err = svc.Validate(ctx, "spring-10", 100000, "1.2.3.4")
	require.ErrorIs(t, err, domain.ErrCouponMinPurchase)
	_, err = svc.Validate(ctx, "NOPE", 2000000, "1.2.3.4")
	require.ErrorIs(t, err, domain.ErrCouponInvalid)
}

func TestACouponCreatedByTheServiceWorksAtCheckout(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	created, err := s.couponService().Create(ctx, springCoupon())
	require.NoError(t, err)
	s.fillCart(t, u.ID, map[string]int{v.ID: 2})

	order, err := s.checkout(u.ID, "spring-10")

	require.NoError(t, err)
	assert.Equal(t, int64(1800000), order.Total)
	used, err := s.coupons.FindByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, used.UsedCount)
}
