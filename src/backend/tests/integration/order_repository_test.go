package integration

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

func TestOrderIsSavedWithItemsAndStockGoesDown(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive) // base price 1,000,000
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)

	placed, err := s.placeOrder(ctx, u.ID, map[string]int{v.ID: 2}, nil)
	require.NoError(t, err)

	assert.Equal(t, 3, s.stockOf(t, v.ID))
	got, err := s.orders.FindByID(ctx, placed.ID)
	require.NoError(t, err)
	assert.Equal(t, u.ID, got.UserID)
	assert.Equal(t, domain.OrderPending, got.Status)
	assert.Equal(t, int64(2000000), got.Subtotal)
	assert.Equal(t, int64(2000000), got.Total)
	assert.Equal(t, "Hamedan", got.Shipping.City)
	require.Len(t, got.Items, 1)
	item := got.Items[0]
	assert.Equal(t, "Floral dress", item.ProductName)
	assert.Equal(t, "M", item.Size)
	assert.Equal(t, int64(1000000), item.UnitPrice)
	assert.Equal(t, int64(2000000), item.LineTotal)
	assert.Equal(t, v.ID, item.VariantID)
}

func TestOldOrdersKeepTheirPriceAfterTheProductChanges(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	placed, err := s.placeOrder(ctx, u.ID, map[string]int{v.ID: 1}, nil)
	require.NoError(t, err)

	p.Name = "Renamed dress"
	p.BasePrice = 9000000
	require.NoError(t, s.catalog.products.Update(ctx, p))

	got, err := s.orders.FindByID(ctx, placed.ID)
	require.NoError(t, err)
	assert.Equal(t, "Floral dress", got.Items[0].ProductName)
	assert.Equal(t, int64(1000000), got.Items[0].UnitPrice)
}

func TestFailedOrderRollsBackEverything(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	plenty := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	scarce := s.catalog.variant(t, p.ID, "L", "Red", "F-L-R", 1)
	coupon := newCoupon("SPRING10")
	coupon.MinPurchase = 0
	require.NoError(t, s.coupons.Create(ctx, coupon))

	// The first line is fine, the second asks for more than is in stock.
	_, err := s.placeOrder(ctx, u.ID, map[string]int{plenty.ID: 2, scarce.ID: 3}, coupon)

	require.ErrorIs(t, err, domain.ErrOutOfStock)
	assert.Equal(t, 5, s.stockOf(t, plenty.ID))
	assert.Equal(t, 1, s.stockOf(t, scarce.ID))
	assert.Equal(t, 0, s.orderCount(t))
	got, err := s.coupons.FindByID(ctx, coupon.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, got.UsedCount)
}

func TestOrderWithCouponCountsItsUsage(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	coupon := newCoupon("SPRING10") // 10 percent, minimum 500,000, limit 2
	require.NoError(t, s.coupons.Create(ctx, coupon))

	placed, err := s.placeOrder(ctx, u.ID, map[string]int{v.ID: 2}, coupon)
	require.NoError(t, err)

	got, err := s.orders.FindByID(ctx, placed.ID)
	require.NoError(t, err)
	require.NotNil(t, got.CouponID)
	assert.Equal(t, coupon.ID, *got.CouponID)
	require.NotNil(t, got.CouponCode)
	assert.Equal(t, "SPRING10", *got.CouponCode)
	assert.Equal(t, int64(2000000), got.Subtotal)
	assert.Equal(t, int64(200000), got.DiscountAmount)
	assert.Equal(t, int64(1800000), got.Total)
	used, err := s.coupons.FindByID(ctx, coupon.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, used.UsedCount)
}

func TestStockCannotBeDecreasedBelowZero(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 2)

	require.ErrorIs(t, s.stock.Decrease(ctx, v.ID, 3), domain.ErrOutOfStock)
	require.NoError(t, s.stock.Decrease(ctx, v.ID, 2))
	require.ErrorIs(t, s.stock.Decrease(ctx, v.ID, 1), domain.ErrOutOfStock)
	require.NoError(t, s.stock.Increase(ctx, v.ID, 5))
	assert.Equal(t, 5, s.stockOf(t, v.ID))
	require.ErrorIs(t, s.stock.Increase(ctx, ghostID, 1), domain.ErrNotFound)
}

func TestLockVariantsReportsPriceAndAvailability(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	active := s.product(t, "Floral dress", domain.ProductActive)
	hidden := s.product(t, "Hidden dress", domain.ProductHidden)
	price := int64(1500000)
	special := &domain.Variant{ProductID: active.ID, Size: "L", Color: "Red", SKU: "F-L-R", Price: &price, Stock: 2}
	require.NoError(t, s.catalog.variants.Create(ctx, special))
	plain := s.catalog.variant(t, active.ID, "M", "Red", "F-M-R", 5)
	inHidden := s.catalog.variant(t, hidden.ID, "M", "Blue", "H-M-B", 3)

	var got []domain.OrderableVariant
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		got, err = s.stock.LockVariants(ctx, []string{special.ID, plain.ID, inHidden.ID, ghostID})
		return err
	})

	require.NoError(t, err)
	require.Len(t, got, 3, "unknown ids are simply absent")
	bySKU := map[string]domain.OrderableVariant{}
	for _, v := range got {
		bySKU[v.SKU] = v
	}
	assert.Equal(t, int64(1000000), bySKU["F-M-R"].UnitPrice)
	assert.Equal(t, int64(1500000), bySKU["F-L-R"].UnitPrice)
	assert.True(t, bySKU["F-M-R"].Available)
	assert.False(t, bySKU["H-M-B"].Available)
}

func TestOrderListFiltersByUserAndStatus(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	sara := s.user(t, "sara@example.com")
	mina := s.user(t, "mina@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 20)
	first, err := s.placeOrder(ctx, sara.ID, map[string]int{v.ID: 1}, nil)
	require.NoError(t, err)
	_, err = s.placeOrder(ctx, sara.ID, map[string]int{v.ID: 2}, nil)
	require.NoError(t, err)
	_, err = s.placeOrder(ctx, mina.ID, map[string]int{v.ID: 3}, nil)
	require.NoError(t, err)
	ok, err := s.orders.UpdateStatus(ctx, first.ID, domain.OrderPending, domain.OrderConfirmed)
	require.NoError(t, err)
	require.True(t, ok)

	all, err := s.orders.List(ctx, domain.OrderFilter{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, 3, all.Total)
	assert.Len(t, all.Items, 3)

	mine, err := s.orders.List(ctx, domain.OrderFilter{Page: 1, PageSize: 10, UserID: sara.ID})
	require.NoError(t, err)
	assert.Equal(t, 2, mine.Total)
	for _, o := range mine.Items {
		assert.Equal(t, "sara@example.com", o.UserEmail)
	}

	pending, err := s.orders.List(ctx, domain.OrderFilter{Page: 1, PageSize: 10, Status: "pending"})
	require.NoError(t, err)
	assert.Equal(t, 2, pending.Total)

	page2, err := s.orders.List(ctx, domain.OrderFilter{Page: 2, PageSize: 2})
	require.NoError(t, err)
	assert.Equal(t, 3, page2.Total)
	assert.Len(t, page2.Items, 1)
	assert.Equal(t, 1, page2.Items[0].ItemCount)
}

func TestOrderStatusUpdateOnlyWorksFromTheExpectedStatus(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	placed, err := s.placeOrder(ctx, u.ID, map[string]int{v.ID: 1}, nil)
	require.NoError(t, err)

	ok, err := s.orders.UpdateStatus(ctx, placed.ID, domain.OrderPending, domain.OrderConfirmed)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = s.orders.UpdateStatus(ctx, placed.ID, domain.OrderPending, domain.OrderConfirmed)
	require.NoError(t, err)
	assert.False(t, ok, "someone already changed it")

	_, err = s.orders.FindByID(ctx, ghostID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestOnlyOneBuyerGetsTheLastItem(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "LAST-1", 1)
	const buyers = 6
	ids := make([]string, buyers)
	for i := range ids {
		ids[i] = s.user(t, "buyer"+string(rune('a'+i))+"@example.com").ID
	}

	var wg sync.WaitGroup
	results := make(chan error, buyers)
	for _, id := range ids {
		wg.Add(1)
		go func(userID string) {
			defer wg.Done()
			_, err := s.placeOrder(ctx, userID, map[string]int{v.ID: 1}, nil)
			results <- err
		}(id)
	}
	wg.Wait()
	close(results)

	bought, soldOut := 0, 0
	for err := range results {
		switch {
		case err == nil:
			bought++
		case errors.Is(err, domain.ErrOutOfStock):
			soldOut++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	assert.Equal(t, 1, bought)
	assert.Equal(t, buyers-1, soldOut)
	assert.Equal(t, 0, s.stockOf(t, v.ID))
	assert.Equal(t, 1, s.orderCount(t))
}
