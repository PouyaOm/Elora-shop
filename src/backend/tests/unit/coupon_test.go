package unit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

func ptrTime(t time.Time) *time.Time { return &t }
func ptrInt(n int) *int              { return &n }

func TestPercentDiscountRoundsDown(t *testing.T) {
	c := &domain.Coupon{Type: domain.CouponPercent, Value: 10}

	assert.Equal(t, int64(199999), c.Discount(1999999))
	assert.Equal(t, int64(0), c.Discount(0))
}

func TestFixedDiscountIsNeverMoreThanTheSubtotal(t *testing.T) {
	c := &domain.Coupon{Type: domain.CouponFixed, Value: 500000}

	assert.Equal(t, int64(500000), c.Discount(900000))
	assert.Equal(t, int64(300000), c.Discount(300000))
}

func TestUnknownCouponTypeGivesNoDiscount(t *testing.T) {
	c := &domain.Coupon{Type: "weird", Value: 10}

	assert.Equal(t, int64(0), c.Discount(100000))
}

func TestCouponCheck(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	valid := func() *domain.Coupon {
		return &domain.Coupon{
			Type: domain.CouponPercent, Value: 10, MinPurchase: 500000, Active: true,
			ExpiresAt: ptrTime(now.Add(time.Hour)), UsageLimit: ptrInt(3), UsedCount: 2,
		}
	}

	cases := []struct {
		name     string
		change   func(c *domain.Coupon)
		subtotal int64
		want     error
	}{
		{"valid", func(c *domain.Coupon) {}, 600000, nil},
		{"exactly the minimum", func(c *domain.Coupon) {}, 500000, nil},
		{"below the minimum", func(c *domain.Coupon) {}, 499999, domain.ErrCouponMinPurchase},
		{"inactive", func(c *domain.Coupon) { c.Active = false }, 600000, domain.ErrCouponInvalid},
		{"expired", func(c *domain.Coupon) { c.ExpiresAt = ptrTime(now.Add(-time.Second)) }, 600000, domain.ErrCouponExpired},
		{"expires right now", func(c *domain.Coupon) { c.ExpiresAt = ptrTime(now) }, 600000, domain.ErrCouponExpired},
		{"no expiry", func(c *domain.Coupon) { c.ExpiresAt = nil }, 600000, nil},
		{"limit reached", func(c *domain.Coupon) { c.UsedCount = 3 }, 600000, domain.ErrCouponExhausted},
		{"no limit", func(c *domain.Coupon) { c.UsageLimit = nil; c.UsedCount = 999 }, 600000, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := valid()
			tc.change(c)

			err := c.Check(now, tc.subtotal)

			if tc.want == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.want)
			}
		})
	}
}
