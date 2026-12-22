package integration

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

func (s *shop) orderService() *usecase.OrderService {
	return usecase.NewOrderService(s.tx, s.carts, s.stock, s.orders, s.coupons)
}

func (s *shop) fillCart(t *testing.T, userID string, lines map[string]int) {
	ctx := context.Background()
	cart, err := s.carts.GetOrCreate(ctx, userID)
	require.NoError(t, err)
	for variantID, qty := range lines {
		require.NoError(t, s.carts.AddItem(ctx, cart.ID, variantID, qty))
	}
}

func goodShipping() usecase.ShippingInput {
	return usecase.ShippingInput{
		Name: "Sara Ahmadi", Phone: "09123456789", City: "Hamedan",
		Address: "Bu-Ali street, no. 12", PostalCode: "6517123456",
	}
}

func (s *shop) checkout(userID, couponCode string) (*domain.Order, error) {
	return s.orderService().Create(context.Background(), usecase.CreateOrderInput{
		UserID: userID, Shipping: goodShipping(), CouponCode: couponCode,
	})
}

func (s *shop) cartQuantities(t *testing.T, userID string) map[string]int {
	cart, err := s.carts.GetOrCreate(context.Background(), userID)
	require.NoError(t, err)
	out := map[string]int{}
	for _, it := range cart.Items {
		out[it.VariantID] = it.Quantity
	}
	return out
}

func TestCheckoutSavesTheOrderEmptiesTheCartAndLowersStock(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	dress := s.product(t, "Floral dress", domain.ProductActive) // base price 1,000,000
	v1 := s.catalog.variant(t, dress.ID, "M", "Red", "F-M-R", 5)
	top := s.product(t, "Silk top", domain.ProductActive)
	v2 := s.catalog.variant(t, top.ID, "S", "Black", "T-S-B", 3)
	s.fillCart(t, u.ID, map[string]int{v1.ID: 2, v2.ID: 1})

	order, err := s.checkout(u.ID, "")

	require.NoError(t, err)
	assert.Equal(t, int64(3000000), order.Total)
	assert.Equal(t, 3, s.stockOf(t, v1.ID))
	assert.Equal(t, 2, s.stockOf(t, v2.ID))
	assert.Empty(t, s.cartQuantities(t, u.ID))
	saved, err := s.orders.FindByID(ctx, order.ID)
	require.NoError(t, err)
	assert.Len(t, saved.Items, 2)
	assert.Equal(t, "Hamedan", saved.Shipping.City)
}

func TestCheckoutChangesNothingWhenAnyLineCannotBeOrdered(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	plenty := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	scarce := s.catalog.variant(t, p.ID, "L", "Red", "F-L-R", 3)
	coupon := newCoupon("SPRING10")
	coupon.MinPurchase = 0
	require.NoError(t, s.coupons.Create(ctx, coupon))
	s.fillCart(t, u.ID, map[string]int{plenty.ID: 2, scarce.ID: 3})
	// Someone else buys two of the three L while this cart is waiting.
	require.NoError(t, s.stock.Decrease(ctx, scarce.ID, 2))

	_, err := s.checkout(u.ID, "SPRING10")

	var stockErr *domain.StockError
	require.ErrorAs(t, err, &stockErr)
	require.Len(t, stockErr.Problems, 1)
	assert.Equal(t, scarce.ID, stockErr.Problems[0].VariantID)
	assert.Equal(t, 1, stockErr.Problems[0].InStock)
	assert.Equal(t, 3, stockErr.Problems[0].Requested)
	assert.Equal(t, 5, s.stockOf(t, plenty.ID))
	assert.Equal(t, map[string]int{plenty.ID: 2, scarce.ID: 3}, s.cartQuantities(t, u.ID), "the cart is kept")
	assert.Equal(t, 0, s.orderCount(t))
	used, err := s.coupons.FindByID(ctx, coupon.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, used.UsedCount)
}

func TestCheckoutWithAHiddenProductIsRefused(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	s.fillCart(t, u.ID, map[string]int{v.ID: 1})
	p.Status = domain.ProductHidden
	require.NoError(t, s.catalog.products.Update(ctx, p))

	_, err := s.checkout(u.ID, "")

	var stockErr *domain.StockError
	require.ErrorAs(t, err, &stockErr)
	assert.True(t, stockErr.Problems[0].Unavailable)
	assert.Equal(t, 5, s.stockOf(t, v.ID))
}

func TestCheckoutWithACouponCountsItsUse(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	coupon := newCoupon("SPRING10") // 10 percent, minimum 500,000, limit 2
	require.NoError(t, s.coupons.Create(ctx, coupon))
	s.fillCart(t, u.ID, map[string]int{v.ID: 2})

	order, err := s.checkout(u.ID, "spring10")

	require.NoError(t, err)
	assert.Equal(t, int64(200000), order.DiscountAmount)
	assert.Equal(t, int64(1800000), order.Total)
	used, err := s.coupons.FindByID(ctx, coupon.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, used.UsedCount)
}

func TestCheckoutWithAnUnknownCouponChangesNothing(t *testing.T) {
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	s.fillCart(t, u.ID, map[string]int{v.ID: 1})

	_, err := s.checkout(u.ID, "NOPE")

	require.ErrorIs(t, err, domain.ErrCouponInvalid)
	assert.Equal(t, 5, s.stockOf(t, v.ID))
	assert.Equal(t, map[string]int{v.ID: 1}, s.cartQuantities(t, u.ID))
}

func TestSixCustomersCheckingOutTheLastItemOnlyOneWins(t *testing.T) {
	s := newShop(t)
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "LAST-1", 1)
	const buyers = 6
	ids := make([]string, buyers)
	for i := range ids {
		ids[i] = s.user(t, "buyer"+string(rune('a'+i))+"@example.com").ID
		s.fillCart(t, ids[i], map[string]int{v.ID: 1})
	}

	var wg sync.WaitGroup
	results := make(chan error, buyers)
	for _, id := range ids {
		wg.Add(1)
		go func(userID string) {
			defer wg.Done()
			_, err := s.checkout(userID, "")
			results <- err
		}(id)
	}
	wg.Wait()
	close(results)

	bought, refused := 0, 0
	for err := range results {
		switch {
		case err == nil:
			bought++
		case errors.Is(err, domain.ErrOutOfStock):
			refused++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	assert.Equal(t, 1, bought)
	assert.Equal(t, buyers-1, refused)
	assert.Equal(t, 0, s.stockOf(t, v.ID))
	assert.Equal(t, 1, s.orderCount(t))
	kept := 0
	for _, id := range ids {
		if len(s.cartQuantities(t, id)) == 1 {
			kept++
		}
	}
	assert.Equal(t, buyers-1, kept, "everyone who lost still has the item in the cart")
}

func TestPressingTheOrderButtonTwiceCreatesOneOrder(t *testing.T) {
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 10)
	s.fillCart(t, u.ID, map[string]int{v.ID: 2})

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.checkout(u.ID, "")
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	ok, empty := 0, 0
	for err := range results {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, domain.ErrEmptyCart):
			empty++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	assert.Equal(t, 1, ok)
	assert.Equal(t, 1, empty)
	assert.Equal(t, 1, s.orderCount(t))
	assert.Equal(t, 8, s.stockOf(t, v.ID), "stock was taken once")
}

func TestCartsWithTheSameVariantsInOppositeOrderDoNotDeadlock(t *testing.T) {
	s := newShop(t)
	p := s.product(t, "Floral dress", domain.ProductActive)
	a := s.catalog.variant(t, p.ID, "M", "Red", "A-1", 1000)
	b := s.catalog.variant(t, p.ID, "L", "Red", "B-1", 1000)

	for round := 0; round < 8; round++ {
		u1 := s.user(t, "first"+string(rune('a'+round))+"@example.com")
		u2 := s.user(t, "second"+string(rune('a'+round))+"@example.com")
		s.fillCart(t, u1.ID, map[string]int{a.ID: 1})
		s.fillCart(t, u1.ID, map[string]int{b.ID: 1})
		s.fillCart(t, u2.ID, map[string]int{b.ID: 1})
		s.fillCart(t, u2.ID, map[string]int{a.ID: 1})

		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for _, id := range []string{u1.ID, u2.ID} {
			wg.Add(1)
			go func(userID string) {
				defer wg.Done()
				_, err := s.checkout(userID, "")
				errs <- err
			}(id)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}
	}
	assert.Equal(t, 16, s.orderCount(t))
	assert.Equal(t, 1000-16, s.stockOf(t, a.ID))
	assert.Equal(t, 1000-16, s.stockOf(t, b.ID))
}

func TestCancelGivesStockAndCouponBackExactlyOnce(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	coupon := newCoupon("SPRING10")
	require.NoError(t, s.coupons.Create(ctx, coupon))
	s.fillCart(t, u.ID, map[string]int{v.ID: 2})
	order, err := s.checkout(u.ID, "SPRING10")
	require.NoError(t, err)
	require.Equal(t, 3, s.stockOf(t, v.ID))

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.orderService().Cancel(ctx, u.ID, order.ID)
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	ok, refused := 0, 0
	for err := range results {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, domain.ErrInvalidStatusChange):
			refused++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	assert.Equal(t, 1, ok)
	assert.Equal(t, 1, refused)
	assert.Equal(t, 5, s.stockOf(t, v.ID), "stock came back once, not twice")
	used, err := s.coupons.FindByID(ctx, coupon.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, used.UsedCount)
	got, err := s.orders.FindByID(ctx, order.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.OrderCancelled, got.Status)
}

func TestCustomersCannotReachEachOthersOrders(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	sara := s.user(t, "sara@example.com")
	mina := s.user(t, "mina@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	s.fillCart(t, sara.ID, map[string]int{v.ID: 1})
	order, err := s.checkout(sara.ID, "")
	require.NoError(t, err)
	svc := s.orderService()

	_, err = svc.GetMine(ctx, mina.ID, order.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = svc.Cancel(ctx, mina.ID, order.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	list, err := svc.ListMine(ctx, mina.ID, "", 1, 20)
	require.NoError(t, err)
	assert.Equal(t, 0, list.Total)
	own, err := svc.GetMine(ctx, sara.ID, order.ID)
	require.NoError(t, err)
	assert.Equal(t, order.ID, own.ID)
}

func TestAdminMovesAnOrderThroughTheStatusesAndCanCancelIt(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	svc := s.orderService()
	s.fillCart(t, u.ID, map[string]int{v.ID: 2})
	first, err := s.checkout(u.ID, "")
	require.NoError(t, err)

	for _, next := range []domain.OrderStatus{domain.OrderConfirmed, domain.OrderShipped, domain.OrderDelivered} {
		got, err := svc.SetStatus(ctx, first.ID, next)
		require.NoError(t, err)
		assert.Equal(t, next, got.Status)
	}
	_, err = svc.SetStatus(ctx, first.ID, domain.OrderCancelled)
	require.ErrorIs(t, err, domain.ErrInvalidStatusChange)

	s.fillCart(t, u.ID, map[string]int{v.ID: 1})
	second, err := s.checkout(u.ID, "")
	require.NoError(t, err)
	require.Equal(t, 2, s.stockOf(t, v.ID))
	_, err = svc.SetStatus(ctx, second.ID, domain.OrderConfirmed)
	require.NoError(t, err)
	_, err = svc.SetStatus(ctx, second.ID, domain.OrderCancelled)
	require.NoError(t, err)
	assert.Equal(t, 3, s.stockOf(t, v.ID))

	all, err := svc.ListAll(ctx, domain.OrderFilter{Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Equal(t, 2, all.Total)
	delivered, err := svc.ListAll(ctx, domain.OrderFilter{Page: 1, PageSize: 20, Status: "delivered"})
	require.NoError(t, err)
	assert.Equal(t, 1, delivered.Total)
	assert.Equal(t, "sara@example.com", delivered.Items[0].UserEmail)
}
