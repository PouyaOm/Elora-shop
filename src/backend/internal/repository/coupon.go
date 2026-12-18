package repository

import (
	"context"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// CouponRepository stores discount codes. Deleting is soft.
type CouponRepository interface {
	Create(ctx context.Context, c *domain.Coupon) error // domain.ErrCouponCodeTaken on a duplicate code
	FindByID(ctx context.Context, id string) (*domain.Coupon, error)
	// FindByCode ignores upper and lower case.
	FindByCode(ctx context.Context, code string) (*domain.Coupon, error)
	List(ctx context.Context) ([]domain.Coupon, error)
	Update(ctx context.Context, c *domain.Coupon) error
	SoftDelete(ctx context.Context, id string) error
	// IncrementUsage counts one use. It returns false when the limit is reached or the coupon is inactive.
	IncrementUsage(ctx context.Context, id string) (bool, error)
	// DecrementUsage gives one use back, for example when an order is cancelled.
	DecrementUsage(ctx context.Context, id string) error
}
