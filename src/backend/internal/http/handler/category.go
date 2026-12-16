package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

type CategoryHandler struct {
	svc *usecase.CategoryService
}

func NewCategoryHandler(svc *usecase.CategoryService) *CategoryHandler {
	return &CategoryHandler{svc: svc}
}

func (h *CategoryHandler) List(c *gin.Context) {
	list, err := h.svc.List(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToCategoryResponses(list))
}

func (h *CategoryHandler) Get(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	cat, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToCategoryResponse(cat))
}

func (h *CategoryHandler) Create(c *gin.Context) {
	var req dto.CategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	cat, err := h.svc.Create(c.Request.Context(), usecase.CategoryInput{
		Name: req.Name, Slug: req.Slug, ParentID: req.ParentID,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusCreated, dto.ToCategoryResponse(cat))
}

func (h *CategoryHandler) Update(c *gin.Context) {
	id, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	var req dto.CategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ValidationFailed(c, err)
		return
	}
	cat, err := h.svc.Update(c.Request.Context(), id, usecase.CategoryInput{
		Name: req.Name, Slug: req.Slug, ParentID: req.ParentID,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, dto.ToCategoryResponse(cat))
}

func (h *CategoryHandler) Delete(c *gin.Context) {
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
