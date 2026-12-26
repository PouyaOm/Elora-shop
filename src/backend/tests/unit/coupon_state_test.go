package unit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/dto"
)

func TestCouponState(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		coupon domain.Coupon
		want   domain.CouponState
	}{
		{"normal", domain.Coupon{Active: true}, domain.CouponStateActive},
		{"future end date", domain.Coupon{Active: true, ExpiresAt: ptrTime(now.Add(time.Hour))}, domain.CouponStateActive},
		{"switched off", domain.Coupon{Active: false}, domain.CouponStateInactive},
		{"past end date", domain.Coupon{Active: true, ExpiresAt: ptrTime(now.Add(-time.Hour))}, domain.CouponStateExpired},
		{"ends right now", domain.Coupon{Active: true, ExpiresAt: ptrTime(now)}, domain.CouponStateExpired},
		{"used up", domain.Coupon{Active: true, UsageLimit: ptrInt(2), UsedCount: 2}, domain.CouponStateExhausted},
		{"one use left", domain.Coupon{Active: true, UsageLimit: ptrInt(2), UsedCount: 1}, domain.CouponStateActive},
		{"switched off wins over expired", domain.Coupon{Active: false, ExpiresAt: ptrTime(now.Add(-time.Hour))}, domain.CouponStateInactive},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.coupon.State(now))
		})
	}
}

func TestCouponResponseShowsTheStatus(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	c := &domain.Coupon{ID: "c1", Code: "SPRING10", Type: domain.CouponPercent, Value: 10, Active: true,
		UsageLimit: ptrInt(1), UsedCount: 1, CreatedAt: now}

	got := dto.ToCouponResponse(c, now)

	assert.Equal(t, "exhausted", got.Status)
	assert.Equal(t, "percent", got.DiscountType)
	assert.True(t, got.IsActive)
	assert.Equal(t, 1, got.UsedCount)
	assert.NotNil(t, dto.ToCouponResponses(nil, now))
}
