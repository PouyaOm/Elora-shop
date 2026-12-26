package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

// CouponHandler serves the admin's coupon management and the customer's "check this code" call.
type CouponHandler struct {
	svc   *usecase.CouponService
	carts *usecase.CartService
}

func NewCouponHandler(svc *usecase.CouponService, carts *usecase.CartService) *CouponHandler {
	return &CouponHandler{svc: svc, carts: carts}
}

func toCouponInput(req dto.CouponRequest) usecase.CouponInput {
	return usecase.CouponInput{
		Code: req.Code, Type: domain.CouponType(req.DiscountType), Value: req.DiscountValue,
		MinPurchase: req.MinPurchase, ExpiresAt: req.ExpiresAt, UsageLimit: req.UsageLimit, Active: req.IsActive,
	}
}

func (h *CouponHandler) Create(c *gin.Context) {
	var req dto.CouponRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	coupon, err := h.svc.Create(c.Request.Context(), toCouponInput(req))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusCreated, dto.ToCouponResponse(coupon, time.Now()))
}

func (h *CouponHandler) List(c *gin.Context) {
	list, err := h.svc.List(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToCouponResponses(list, time.Now()))
}

func (h *CouponHandler) Get(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	coupon, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToCouponResponse(coupon, time.Now()))
}

func (h *CouponHandler) Update(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	var req dto.CouponRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	coupon, err := h.svc.Update(c.Request.Context(), id, toCouponInput(req))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToCouponResponse(coupon, time.Now()))
}

func (h *CouponHandler) Delete(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, gin.H{"deleted": true})
}

// ---------- customer ----------

// Validate checks a code against the caller's own cart. The total always comes from the server's
// view of the cart, never from the request. Guests (X-Cart-Token) can check codes too.
func (h *CouponHandler) Validate(c *gin.Context) {
	var req dto.ValidateCouponRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	view, err := h.carts.Get(c.Request.Context(), owner(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	preview, err := h.svc.Validate(c.Request.Context(), req.Code, view.Cart.Subtotal(), c.ClientIP())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToCouponPreview(preview))
}
