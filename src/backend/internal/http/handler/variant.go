package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

type VariantHandler struct {
	svc *usecase.ProductService
}

func NewVariantHandler(svc *usecase.ProductService) *VariantHandler {
	return &VariantHandler{svc: svc}
}

func toVariantInput(req dto.VariantRequest) usecase.VariantInput {
	return usecase.VariantInput{Size: req.Size, Color: req.Color, SKU: req.SKU, Price: req.Price, Stock: req.Stock}
}

func (h *VariantHandler) Create(c *gin.Context) {
	productID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	var req dto.VariantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	v, err := h.svc.AddVariant(c.Request.Context(), productID, toVariantInput(req))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusCreated, dto.ToVariantResponse(v))
}

func (h *VariantHandler) Update(c *gin.Context) {
	productID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	variantID, ok := uuidParam(c, "variantId")
	if !ok {
		return
	}
	var req dto.VariantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	v, err := h.svc.UpdateVariant(c.Request.Context(), productID, variantID, toVariantInput(req))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToVariantResponse(v))
}

func (h *VariantHandler) Delete(c *gin.Context) {
	productID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	variantID, ok := uuidParam(c, "variantId")
	if !ok {
		return
	}
	if err := h.svc.DeleteVariant(c.Request.Context(), productID, variantID); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, gin.H{"deleted": true})
}
