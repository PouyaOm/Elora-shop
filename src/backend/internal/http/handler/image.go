package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

type ImageHandler struct {
	svc      *usecase.ProductService
	maxBytes int64
}

func NewImageHandler(svc *usecase.ProductService, maxBytes int64) *ImageHandler {
	return &ImageHandler{svc: svc, maxBytes: maxBytes}
}

func (h *ImageHandler) Upload(c *gin.Context) {
	productID, ok := uuidParam(c, "id")
	if !ok {
		return
	}

	// Stop reading early if someone sends far more than allowed (1 MB extra for form overhead).
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxBytes+(1<<20))
	fh, err := c.FormFile("image")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Error(c, domain.ErrFileTooLarge)
			return
		}
		response.Error(c, domain.ErrInvalidFile)
		return
	}
	if fh.Size > h.maxBytes {
		response.Error(c, domain.ErrFileTooLarge)
		return
	}

	f, err := fh.Open()
	if err != nil {
		response.Error(c, err)
		return
	}
	defer f.Close()

	img, err := h.svc.AddImage(c.Request.Context(), productID, f)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusCreated, dto.ToImageResponse(img))
}

func (h *ImageHandler) Delete(c *gin.Context) {
	productID, ok := uuidParam(c, "id")
	if !ok {
		return
	}
	imageID, ok := uuidParam(c, "imageId")
	if !ok {
		return
	}
	if err := h.svc.DeleteImage(c.Request.Context(), productID, imageID); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, http.StatusOK, gin.H{"deleted": true})
}
