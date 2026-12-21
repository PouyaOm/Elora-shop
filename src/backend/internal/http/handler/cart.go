package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/middleware"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

const guestTokenHeader = "X-Cart-Token"

type CartHandler struct {
	svc *usecase.CartService
}

func NewCartHandler(svc *usecase.CartService) *CartHandler {
	return &CartHandler{svc: svc}
}

// guestToken returns the token from the header, or "" when it is missing or malformed.
func guestToken(c *gin.Context) string {
	token := c.GetHeader(guestTokenHeader)
	if usecase.ValidGuestToken(token) {
		return token
	}
	return ""
}

func owner(c *gin.Context) usecase.CartOwner {
	return usecase.CartOwner{UserID: middleware.UserID(c), GuestToken: guestToken(c)}
}

func writeCart(c *gin.Context, view *usecase.CartView) {
	if view.GuestToken != "" {
		c.Header(guestTokenHeader, view.GuestToken)
	}
	response.OK(c, http.StatusOK, dto.ToCartResponse(view))
}

func (h *CartHandler) Get(c *gin.Context) {
	view, err := h.svc.Get(c.Request.Context(), owner(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	writeCart(c, view)
}

func (h *CartHandler) AddItem(c *gin.Context) {
	var req dto.AddCartItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	view, err := h.svc.AddItem(c.Request.Context(), owner(c), req.VariantID, req.Quantity)
	if err != nil {
		response.Error(c, err)
		return
	}
	writeCart(c, view)
}

func (h *CartHandler) SetQuantity(c *gin.Context) {
	variantID, ok := uuidParam(c, "variantId")
	if !ok {
		return
	}
	var req dto.SetCartQuantityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	view, err := h.svc.SetQuantity(c.Request.Context(), owner(c), variantID, req.Quantity)
	if err != nil {
		response.Error(c, err)
		return
	}
	writeCart(c, view)
}

func (h *CartHandler) RemoveItem(c *gin.Context) {
	variantID, ok := uuidParam(c, "variantId")
	if !ok {
		return
	}
	view, err := h.svc.RemoveItem(c.Request.Context(), owner(c), variantID)
	if err != nil {
		response.Error(c, err)
		return
	}
	writeCart(c, view)
}

func (h *CartHandler) Clear(c *gin.Context) {
	view, err := h.svc.Clear(c.Request.Context(), owner(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	writeCart(c, view)
}

func (h *CartHandler) Merge(c *gin.Context) {
	view, err := h.svc.Merge(c.Request.Context(), middleware.UserID(c), guestToken(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	writeCart(c, view)
}
