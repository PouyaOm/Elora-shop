package unit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

func TestCartSubtotalSkipsUnavailableItems(t *testing.T) {
	cart := &domain.Cart{Items: []domain.CartItem{
		{UnitPrice: 1000000, Quantity: 2, Available: true},
		{UnitPrice: 800000, Quantity: 1, Available: true},
		{UnitPrice: 5000000, Quantity: 1, Available: false},
	}}

	assert.Equal(t, int64(2800000), cart.Subtotal())
}

func TestEmptyCartSubtotalIsZero(t *testing.T) {
	assert.Equal(t, int64(0), (&domain.Cart{}).Subtotal())
}

func TestCartItemLineTotal(t *testing.T) {
	item := domain.CartItem{UnitPrice: 1500000, Quantity: 3}

	assert.Equal(t, int64(4500000), item.LineTotal())
}
