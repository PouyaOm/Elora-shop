package dto

import (
	"time"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

type CouponRequest struct {
	Code          string     `json:"code" binding:"required,max=60"`
	DiscountType  string     `json:"discountType" binding:"required,oneof=percent fixed"`
	DiscountValue int64      `json:"discountValue" binding:"gt=0,lte=1000000000000"`
	MinPurchase   int64      `json:"minPurchase" binding:"gte=0,lte=1000000000000"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	UsageLimit    *int       `json:"usageLimit" binding:"omitempty,gt=0,lte=1000000"`
	// IsActive may be left out: a new coupon is active, an update keeps the current value.
	IsActive *bool `json:"isActive"`
}

type ValidateCouponRequest struct {
	Code string `json:"code" binding:"required,max=60"`
}

type CouponResponse struct {
	ID            string     `json:"id"`
	Code          string     `json:"code"`
	DiscountType  string     `json:"discountType"`
	DiscountValue int64      `json:"discountValue"`
	MinPurchase   int64      `json:"minPurchase"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	UsageLimit    *int       `json:"usageLimit"`
	UsedCount     int        `json:"usedCount"`
	IsActive      bool       `json:"isActive"`
	// Status is active, inactive, expired or exhausted.
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type CouponPreviewResponse struct {
	Code           string `json:"code"`
	DiscountType   string `json:"discountType"`
	DiscountValue  int64  `json:"discountValue"`
	Subtotal       int64  `json:"subtotal"`
	DiscountAmount int64  `json:"discountAmount"`
	Total          int64  `json:"total"`
}

func ToCouponResponse(c *domain.Coupon, now time.Time) CouponResponse {
	return CouponResponse{
		ID: c.ID, Code: c.Code, DiscountType: string(c.Type), DiscountValue: c.Value,
		MinPurchase: c.MinPurchase, ExpiresAt: c.ExpiresAt, UsageLimit: c.UsageLimit,
		UsedCount: c.UsedCount, IsActive: c.Active, Status: string(c.State(now)), CreatedAt: c.CreatedAt,
	}
}

func ToCouponResponses(list []domain.Coupon, now time.Time) []CouponResponse {
	out := make([]CouponResponse, 0, len(list))
	for i := range list {
		out = append(out, ToCouponResponse(&list[i], now))
	}
	return out
}

func ToCouponPreview(p *usecase.CouponPreview) CouponPreviewResponse {
	return CouponPreviewResponse{
		Code: p.Code, DiscountType: string(p.Type), DiscountValue: p.Value,
		Subtotal: p.Subtotal, DiscountAmount: p.Discount, Total: p.Total,
	}
}
