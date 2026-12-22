package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/middleware"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

type OrderHandler struct {
	svc *usecase.OrderService
}

func NewOrderHandler(svc *usecase.OrderService) *OrderHandler {
	return &OrderHandler{svc: svc}
}

// ---------- customer ----------

func (h *OrderHandler) Create(c *gin.Context) {
	var req dto.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	order, err := h.svc.Create(c.Request.Context(), usecase.CreateOrderInput{
		UserID: middleware.UserID(c),
		Shipping: usecase.ShippingInput{
			Name: req.Shipping.Name, Phone: req.Shipping.Phone, City: req.Shipping.City,
			Address: req.Shipping.Address, PostalCode: req.Shipping.PostalCode,
		},
		CouponCode: req.CouponCode,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusCreated, dto.ToOrderResponse(order, false))
}

func (h *OrderHandler) List(c *gin.Context) {
	var q dto.OrderListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	page, err := h.svc.ListMine(c.Request.Context(), middleware.UserID(c), q.Status, q.Page, q.PageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToOrderPage(page, false))
}

func (h *OrderHandler) Get(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	order, err := h.svc.GetMine(c.Request.Context(), middleware.UserID(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToOrderResponse(order, false))
}

func (h *OrderHandler) Cancel(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	order, err := h.svc.Cancel(c.Request.Context(), middleware.UserID(c), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToOrderResponse(order, false))
}

// ---------- admin ----------

func (h *OrderHandler) AdminList(c *gin.Context) {
	var q dto.AdminOrderListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	page, err := h.svc.ListAll(c.Request.Context(), domain.OrderFilter{
		Page: q.Page, PageSize: q.PageSize, Status: q.Status, UserID: q.UserID,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToOrderPage(page, true))
}

func (h *OrderHandler) AdminGet(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	order, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToOrderResponse(order, true))
}

func (h *OrderHandler) AdminUpdateStatus(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	var req dto.UpdateOrderStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	order, err := h.svc.SetStatus(c.Request.Context(), id, domain.OrderStatus(req.Status))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToOrderResponse(order, true))
}
