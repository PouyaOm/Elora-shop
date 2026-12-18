package domain

import "time"

type CouponType string

const (
	CouponPercent CouponType = "percent" 
	CouponFixed   CouponType = "fixed"   
)

type Coupon struct {
	ID          string
	Code        string
	Type        CouponType
	Value       int64
	MinPurchase int64
	ExpiresAt   *time.Time
	UsageLimit  *int
	UsedCount   int
	Active      bool
	CreatedAt   time.Time
}

// Discount returns the amount taken off the subtotal. It is never more than the subtotal.
func (c *Coupon) Discount(subtotal int64) int64 {
	var d int64
	switch c.Type {
	case CouponPercent:
		d = subtotal * c.Value / 100
	case CouponFixed:
		d = c.Value
	}
	if d > subtotal {
		d = subtotal
	}
	if d < 0 {
		d = 0
	}
	return d
}

// Check says whether the coupon can be used for an order of this size at this time.
func (c *Coupon) Check(now time.Time, subtotal int64) error {
	if !c.Active {
		return ErrCouponInvalid
	}
	if c.ExpiresAt != nil && !now.Before(*c.ExpiresAt) {
		return ErrCouponExpired
	}
	if c.UsageLimit != nil && c.UsedCount >= *c.UsageLimit {
		return ErrCouponExhausted
	}
	if subtotal < c.MinPurchase {
		return ErrCouponMinPurchase
	}
	return nil
}
