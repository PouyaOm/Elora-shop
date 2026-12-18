package unit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

func TestOrderStatusTransitions(t *testing.T) {
	allowed := map[[2]domain.OrderStatus]bool{
		{domain.OrderPending, domain.OrderConfirmed}:   true,
		{domain.OrderPending, domain.OrderCancelled}:   true,
		{domain.OrderConfirmed, domain.OrderShipped}:   true,
		{domain.OrderConfirmed, domain.OrderCancelled}: true,
		{domain.OrderShipped, domain.OrderDelivered}:   true,
	}
	all := []domain.OrderStatus{
		domain.OrderPending, domain.OrderConfirmed, domain.OrderShipped, domain.OrderDelivered, domain.OrderCancelled,
	}

	for _, from := range all {
		for _, to := range all {
			want := allowed[[2]domain.OrderStatus{from, to}]
			assert.Equal(t, want, domain.CanTransition(from, to), "%s -> %s", from, to)
		}
	}
}

func TestFinishedOrdersCannotChange(t *testing.T) {
	for _, to := range []domain.OrderStatus{domain.OrderPending, domain.OrderConfirmed, domain.OrderShipped} {
		assert.False(t, domain.CanTransition(domain.OrderDelivered, to))
		assert.False(t, domain.CanTransition(domain.OrderCancelled, to))
	}
}

func TestUnknownStatusIsNotValid(t *testing.T) {
	assert.True(t, domain.OrderShipped.Valid())
	assert.False(t, domain.OrderStatus("weird").Valid())
	assert.False(t, domain.OrderStatus("").Valid())
}
