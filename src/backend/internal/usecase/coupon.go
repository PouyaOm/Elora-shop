package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

// A code is 3 to 40 letters (any language), digits, hyphens or underscores.
var couponCodePattern = regexp.MustCompile(`^[\p{L}\p{N}_-]{3,40}$`)

// CouponInput is the data of a coupon being created or updated.
type CouponInput struct {
	Code        string
	Type        domain.CouponType
	Value       int64
	MinPurchase int64
	ExpiresAt   *time.Time
	UsageLimit  *int
	Active      *bool
}

// CouponPreview is what a customer sees when checking a code against the cart.
type CouponPreview struct {
	Code     string
	Type     domain.CouponType
	Value    int64
	Subtotal int64
	Discount int64
	Total    int64
}

// CouponService contains the coupon rules: the admin's management and the customer's check.
type CouponService struct {
	coupons repository.CouponRepository
	limiter LoginLimiter 
	log     *slog.Logger
	now     func() time.Time
}

func NewCouponService(coupons repository.CouponRepository, limiter LoginLimiter, log *slog.Logger) *CouponService {
	return &CouponService{coupons: coupons, limiter: limiter, log: log, now: time.Now}
}

func (s *CouponService) WithClock(now func() time.Time) *CouponService {
	s.now = now
	return s
}

// build checks the input and returns the coupon to save. existing is nil when creating.
func (s *CouponService) build(in CouponInput, existing *domain.Coupon) (*domain.Coupon, error) {
	fields := map[string]string{}

	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if !couponCodePattern.MatchString(code) {
		fields["code"] = "کد باید ۳ تا ۴۰ نویسه باشد و فقط حرف، عدد، خط تیره یا زیرخط داشته باشد"
	}

	switch in.Type {
	case domain.CouponPercent:
		if in.Value < 1 || in.Value > 100 {
			fields["discountValue"] = "درصد تخفیف باید بین ۱ تا ۱۰۰ باشد"
		}
	case domain.CouponFixed:
		if in.Value < 1 {
			fields["discountValue"] = "مبلغ تخفیف باید بیشتر از صفر باشد"
		}
	default:
		fields["discountType"] = "نوع تخفیف باید percent یا fixed باشد"
	}

	if in.MinPurchase < 0 {
		fields["minPurchase"] = "حداقل خرید نمی‌تواند منفی باشد"
	}
	if existing == nil && in.ExpiresAt != nil && !in.ExpiresAt.After(s.now()) {
		fields["expiresAt"] = "تاریخ پایان باید در آینده باشد"
	}
	if in.UsageLimit != nil {
		switch {
		case *in.UsageLimit < 1:
			fields["usageLimit"] = "سقف استفاده باید حداقل ۱ باشد"
		case existing != nil && *in.UsageLimit < existing.UsedCount:
			fields["usageLimit"] = fmt.Sprintf("سقف استفاده نمی‌تواند کمتر از تعداد دفعات استفاده‌شده (%d) باشد", existing.UsedCount)
		}
	}
	if len(fields) > 0 {
		return nil, &domain.ValidationError{Fields: fields}
	}

	active := true
	switch {
	case in.Active != nil:
		active = *in.Active
	case existing != nil:
		active = existing.Active
	}
	return &domain.Coupon{
		Code: code, Type: in.Type, Value: in.Value, MinPurchase: in.MinPurchase,
		ExpiresAt: in.ExpiresAt, UsageLimit: in.UsageLimit, Active: active,
	}, nil
}

func (s *CouponService) Create(ctx context.Context, in CouponInput) (*domain.Coupon, error) {
	c, err := s.build(in, nil)
	if err != nil {
		return nil, err
	}
	if err := s.coupons.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *CouponService) Get(ctx context.Context, id string) (*domain.Coupon, error) {
	return s.coupons.FindByID(ctx, id)
}

func (s *CouponService) List(ctx context.Context) ([]domain.Coupon, error) {
	return s.coupons.List(ctx)
}

func (s *CouponService) Update(ctx context.Context, id string, in CouponInput) (*domain.Coupon, error) {
	existing, err := s.coupons.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	c, err := s.build(in, existing)
	if err != nil {
		return nil, err
	}
	c.ID = id
	if err := s.coupons.Update(ctx, c); err != nil {
		return nil, err
	}
	return s.coupons.FindByID(ctx, id)
}

// Delete hides the coupon. Orders that used it keep their record of it.
func (s *CouponService) Delete(ctx context.Context, id string) error {
	return s.coupons.SoftDelete(ctx, id)
}

// Validate checks a code against the cart's subtotal and says what the discount would be.
// Wrong codes are counted per client (ip): after too many, the client is blocked for a while.
// Only a code that does not exist counts, so a client cannot learn which codes exist by trying.
func (s *CouponService) Validate(ctx context.Context, code string, subtotal int64, ip string) (*CouponPreview, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, domain.ErrCouponInvalid
	}
	if subtotal <= 0 {
		return nil, domain.ErrEmptyCart
	}

	key := "coupon:" + ip
	blocked, err := s.limiter.Blocked(ctx, key)
	if err != nil {
		// If Redis is down the check still works, only without the guess limit.
		s.log.Warn("coupon limiter unavailable", "error", err)
	} else if blocked {
		return nil, domain.ErrTooManyAttempts
	}

	c, err := s.coupons.FindByCode(ctx, code)
	if errors.Is(err, domain.ErrNotFound) {
		if err := s.limiter.RecordFailure(ctx, key); err != nil {
			s.log.Warn("coupon limiter unavailable", "error", err)
		}
		return nil, domain.ErrCouponInvalid
	}
	if err != nil {
		return nil, err
	}
	if err := c.Check(s.now(), subtotal); err != nil {
		return nil, err
	}

	discount := c.Discount(subtotal)
	return &CouponPreview{
		Code: c.Code, Type: c.Type, Value: c.Value,
		Subtotal: subtotal, Discount: discount, Total: subtotal - discount,
	}, nil
}
