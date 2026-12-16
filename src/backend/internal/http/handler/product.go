package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

type ProductHandler struct {
	svc *usecase.ProductService
}

func NewProductHandler(svc *usecase.ProductService) *ProductHandler {
	return &ProductHandler{svc: svc}
}

func toProductInput(req dto.ProductRequest) usecase.ProductInput {
	return usecase.ProductInput{
		CategoryID:  req.CategoryID,
		Name:        req.Name,
		Description: req.Description,
		BasePrice:   req.BasePrice,
		Status:      domain.ProductStatus(req.Status),
	}
}

func (h *ProductHandler) List(c *gin.Context) {
	var q dto.ProductListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	page, err := h.svc.List(c.Request.Context(), domain.ProductFilter{
		Page: q.Page, PageSize: q.PageSize, CategoryID: q.CategoryID, Status: q.Status, Query: q.Q,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToProductPage(page))
}

func (h *ProductHandler) Get(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	p, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToProductResponse(p))
}

func (h *ProductHandler) Create(c *gin.Context) {
	var req dto.ProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	p, err := h.svc.Create(c.Request.Context(), toProductInput(req))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusCreated, dto.ToProductResponse(p))
}

func (h *ProductHandler) Update(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	var req dto.ProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	p, err := h.svc.Update(c.Request.Context(), id, toProductInput(req))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToProductResponse(p))
}

func (h *ProductHandler) Delete(c *gin.Context) {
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
