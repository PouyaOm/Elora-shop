package unit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
)

func postJSON(t *testing.T, body string, target any) (int, response.Envelope) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/x", func(c *gin.Context) {
		if err := c.ShouldBindJSON(target); err != nil {
			response.ValidationFailed(c, err)
			return
		}
		c.Status(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)

	var env response.Envelope
	if rec.Body.Len() > 0 {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	}
	return rec.Code, env
}

func TestCategoryRequestAcceptsValidSlug(t *testing.T) {
	code, _ := postJSON(t, `{"name":"Dresses","slug":"maxi-dresses"}`, &dto.CategoryRequest{})

	assert.Equal(t, http.StatusOK, code)
}

func TestCategoryRequestRejectsBadSlugs(t *testing.T) {
	for _, slug := range []string{"Maxi Dresses", "maxi_dresses", "-maxi", "maxi-", "مکسی", "a--b"} {
		code, env := postJSON(t, `{"name":"Dresses","slug":"`+slug+`"}`, &dto.CategoryRequest{})

		assert.Equal(t, http.StatusBadRequest, code, slug)
		require.NotNil(t, env.Error, slug)
		assert.Contains(t, env.Error.Details, "slug", slug)
	}
}

func TestValidationErrorsUseJSONFieldNames(t *testing.T) {
	code, env := postJSON(t, `{}`, &dto.ProductRequest{})

	assert.Equal(t, http.StatusBadRequest, code)
	require.NotNil(t, env.Error)
	assert.Equal(t, "VALIDATION_ERROR", env.Error.Code)
	assert.Contains(t, env.Error.Details, "categoryId")
	assert.Contains(t, env.Error.Details, "basePrice")
	assert.Contains(t, env.Error.Details, "status")
}

func TestProductRequestRejectsUnknownStatus(t *testing.T) {
	body := `{"categoryId":"11111111-1111-1111-1111-111111111111","name":"Floral dress","basePrice":1000,"status":"deleted"}`

	code, env := postJSON(t, body, &dto.ProductRequest{})

	assert.Equal(t, http.StatusBadRequest, code)
	require.NotNil(t, env.Error)
	assert.Contains(t, env.Error.Details, "status")
}

func TestVariantRequestRejectsNegativeStock(t *testing.T) {
	code, env := postJSON(t, `{"size":"M","color":"Red","sku":"DRS-1","stock":-1}`, &dto.VariantRequest{})

	assert.Equal(t, http.StatusBadRequest, code)
	require.NotNil(t, env.Error)
	assert.Contains(t, env.Error.Details, "stock")
}

func TestVariantRequestPriceIsOptional(t *testing.T) {
	code, _ := postJSON(t, `{"size":"M","color":"Red","sku":"DRS-1","stock":5}`, &dto.VariantRequest{})

	assert.Equal(t, http.StatusOK, code)
}

func TestBrokenJSONGivesInvalidJSONError(t *testing.T) {
	code, env := postJSON(t, `{"name":`, &dto.CategoryRequest{})

	assert.Equal(t, http.StatusBadRequest, code)
	require.NotNil(t, env.Error)
	assert.Equal(t, "INVALID_JSON", env.Error.Code)
}
