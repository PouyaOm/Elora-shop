package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

type StoreHandler struct {
	svc *usecase.StoreService
}

func NewStoreHandler(svc *usecase.StoreService) *StoreHandler {
	return &StoreHandler{svc: svc}
}

func (h *StoreHandler) List(c *gin.Context) {
	var q dto.StoreListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	page, err := h.svc.List(c.Request.Context(), domain.StoreFilter{
		Page: q.Page, PageSize: q.PageSize, CategoryID: q.CategoryID,
		Size: q.Size, Color: q.Color, MinPrice: q.MinPrice, MaxPrice: q.MaxPrice,
		InStock: q.InStock, Query: q.Q, Sort: domain.StoreSort(q.Sort),
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToStorePage(page))
}

func (h *StoreHandler) Detail(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	detail, err := h.svc.Detail(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToStoreProductDetail(detail))
}

func (h *StoreHandler) Reviews(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	var q dto.ReviewListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	list, summary, err := h.svc.Reviews(c.Request.Context(), id, q.Page, q.PageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToReviewList(list, summary))
}

func (h *StoreHandler) Facets(c *gin.Context) {
	var q dto.FacetsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	facets, err := h.svc.Facets(c.Request.Context(), q.CategoryID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToFacetsResponse(facets))
}
