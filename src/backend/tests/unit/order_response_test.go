package unit

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
)

func errorResponse(t *testing.T, err error) (int, response.Envelope) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", func(c *gin.Context) { response.Error(c, err) })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	var env response.Envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	return rec.Code, env
}

func TestStockErrorListsEveryProblemLineByVariant(t *testing.T) {
	err := &domain.StockError{Problems: []domain.StockProblem{
		{VariantID: "v-1", ProductName: "Floral dress", Size: "L", Color: "Red", Requested: 3, InStock: 2},
		{VariantID: "v-2", ProductName: "Hidden dress", Size: "M", Color: "Blue", Requested: 1, Unavailable: true},
	}}

	code, env := errorResponse(t, err)

	assert.Equal(t, http.StatusConflict, code)
	require.NotNil(t, env.Error)
	assert.Equal(t, "OUT_OF_STOCK", env.Error.Code)
	require.Len(t, env.Error.Details, 2)
	assert.Contains(t, env.Error.Details["v-1"], "Floral dress")
	assert.Contains(t, env.Error.Details["v-1"], "2")
	assert.Contains(t, env.Error.Details["v-1"], "3")
	assert.Contains(t, env.Error.Details["v-2"], "Hidden dress")
	assert.True(t, errors.Is(err, domain.ErrOutOfStock))
}

func TestValidationErrorBecomesFieldDetails(t *testing.T) {
	code, env := errorResponse(t, &domain.ValidationError{Fields: map[string]string{"phone": "bad", "postalCode": "bad"}})

	assert.Equal(t, http.StatusBadRequest, code)
	assert.Equal(t, "VALIDATION_ERROR", env.Error.Code)
	assert.Equal(t, map[string]string{"phone": "bad", "postalCode": "bad"}, env.Error.Details)
}

func TestOrderBusinessErrorsKeepTheirStatuses(t *testing.T) {
	for err, want := range map[error]int{
		domain.ErrEmptyCart:           http.StatusBadRequest,
		domain.ErrInvalidStatusChange: http.StatusConflict,
		domain.ErrCouponInvalid:       http.StatusBadRequest,
		domain.ErrCouponExpired:       http.StatusBadRequest,
		domain.ErrCouponMinPurchase:   http.StatusBadRequest,
		domain.ErrCouponExhausted:     http.StatusBadRequest,
		domain.ErrCouponCodeTaken:     http.StatusConflict,
	} {
		code, _ := errorResponse(t, err)
		assert.Equal(t, want, code, err.Error())
	}
}

func sampleOrder() *domain.Order {
	code := "SPRING10"
	return &domain.Order{
		ID: "o1", UserID: "u1", Status: domain.OrderPending, Subtotal: 2000000, DiscountAmount: 200000, Total: 1800000,
		CouponCode: &code, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		Shipping: domain.ShippingAddress{Name: "Sara", Phone: "09123456789", City: "Hamedan", Address: "x street", PostalCode: "6517123456"},
		Items: []domain.OrderItem{{ProductID: "p1", VariantID: "v1", ProductName: "Floral dress", Size: "M", Color: "Red", SKU: "F-M-R", UnitPrice: 1000000, Quantity: 2, LineTotal: 2000000}},
	}
}

func TestOrderResponseHidesTheUserIdFromCustomers(t *testing.T) {
	customer := dto.ToOrderResponse(sampleOrder(), false)
	admin := dto.ToOrderResponse(sampleOrder(), true)

	assert.Empty(t, customer.UserID)
	assert.Equal(t, "u1", admin.UserID)
	assert.Equal(t, int64(1800000), customer.Total)
	require.Len(t, customer.Items, 1)
	assert.Equal(t, int64(2000000), customer.Items[0].LineTotal)
	assert.Equal(t, "6517123456", customer.Shipping.PostalCode)
}

func TestOrderPageHidesEmailsFromCustomers(t *testing.T) {
	page := &domain.OrderPage{
		Items: []domain.OrderSummary{{ID: "o1", UserEmail: "sara@example.com", Status: domain.OrderPending, Total: 5, ItemCount: 2}},
		Page:  1, PageSize: 20, Total: 1,
	}

	assert.Empty(t, dto.ToOrderPage(page, false).Items[0].UserEmail)
	assert.Equal(t, "sara@example.com", dto.ToOrderPage(page, true).Items[0].UserEmail)
	assert.NotNil(t, dto.ToOrderPage(&domain.OrderPage{}, false).Items)
}
