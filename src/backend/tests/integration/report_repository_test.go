package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

func (s *shop) setOrderTime(t *testing.T, orderID string, at time.Time) {
	_, err := s.pool.Exec(context.Background(), "UPDATE orders SET created_at = $2 WHERE id = $1::uuid", orderID, at)
	require.NoError(t, err)
}

func TestSalesByDayUsesTheGivenTimeZoneAndSkipsCancelled(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 50)

	late, err := s.placeOrder(ctx, u.ID, map[string]int{v.ID: 2}, nil) // 2,000,000
	require.NoError(t, err)
	next, err := s.placeOrder(ctx, u.ID, map[string]int{v.ID: 1}, nil) // 1,000,000
	require.NoError(t, err)
	cancelled, err := s.placeOrder(ctx, u.ID, map[string]int{v.ID: 5}, nil)
	require.NoError(t, err)
	ok, err := s.orders.UpdateStatus(ctx, cancelled.ID, domain.OrderPending, domain.OrderCancelled)
	require.NoError(t, err)
	require.True(t, ok)

	// 21:00 UTC on March 1st is 00:30 on March 2nd in Tehran.
	s.setOrderTime(t, late.ID, time.Date(2026, 3, 1, 21, 0, 0, 0, time.UTC))
	s.setOrderTime(t, next.ID, time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC))
	s.setOrderTime(t, cancelled.ID, time.Date(2026, 3, 2, 11, 0, 0, 0, time.UTC))
	from := time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)

	tehran, err := s.reports.SalesByDay(ctx, from, to, "Asia/Tehran")
	require.NoError(t, err)
	require.Len(t, tehran, 1)
	assert.Equal(t, 2, tehran[0].Orders)
	assert.Equal(t, int64(3000000), tehran[0].Revenue)
	assert.Equal(t, 2, tehran[0].Day.Day())

	utc, err := s.reports.SalesByDay(ctx, from, to, "UTC")
	require.NoError(t, err)
	require.Len(t, utc, 2)
	assert.Equal(t, 1, utc[0].Day.Day())
	assert.Equal(t, 2, utc[1].Day.Day())
}

func TestTopProductsRankBySoldQuantity(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	dress := s.product(t, "Floral dress", domain.ProductActive)
	top := s.product(t, "Silk top", domain.ProductActive)
	dv := s.catalog.variant(t, dress.ID, "M", "Red", "D-M-R", 50)
	tv := s.catalog.variant(t, top.ID, "S", "Black", "T-S-B", 50)

	_, err := s.placeOrder(ctx, u.ID, map[string]int{dv.ID: 1}, nil)
	require.NoError(t, err)
	_, err = s.placeOrder(ctx, u.ID, map[string]int{tv.ID: 3, dv.ID: 1}, nil)
	require.NoError(t, err)
	from := time.Now().Add(-time.Hour)
	to := time.Now().Add(time.Hour)

	list, err := s.reports.TopProducts(ctx, from, to, 10)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "Silk top", list[0].Name)
	assert.Equal(t, int64(3), list[0].Quantity)
	assert.Equal(t, int64(3000000), list[0].Revenue)
	assert.Equal(t, "Floral dress", list[1].Name)
	assert.Equal(t, int64(2), list[1].Quantity)

	limited, err := s.reports.TopProducts(ctx, from, to, 1)
	require.NoError(t, err)
	assert.Len(t, limited, 1)
}

func TestLowStockListsOnlySellableVariants(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	active := s.product(t, "Floral dress", domain.ProductActive)
	hidden := s.product(t, "Hidden dress", domain.ProductHidden)
	s.catalog.variant(t, active.ID, "M", "Red", "OK-1", 50)
	s.catalog.variant(t, active.ID, "L", "Red", "LOW-2", 2)
	s.catalog.variant(t, active.ID, "S", "Red", "LOW-0", 0)
	s.catalog.variant(t, hidden.ID, "M", "Blue", "HIDDEN-1", 1)
	gone := s.catalog.variant(t, active.ID, "XL", "Red", "GONE-1", 1)
	require.NoError(t, s.catalog.variants.SoftDelete(ctx, active.ID, gone.ID))

	low, err := s.reports.LowStock(ctx, 3, 10)

	require.NoError(t, err)
	skus := []string{}
	for _, item := range low {
		skus = append(skus, item.SKU)
	}
	assert.Equal(t, []string{"LOW-0", "LOW-2"}, skus)
	assert.Equal(t, "Floral dress", low[0].ProductName)
}
