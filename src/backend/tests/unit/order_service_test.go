package unit

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

// ---------- an in-memory shop that behaves like the database ----------
// WithinTx copies the whole state first and puts it back if the function fails, like a rollback.

type shopVariant struct {
	productID, name, size, color, sku string
	price                             int64
	stock                             int
	available                         bool
}

type shopCart struct {
	id    string
	lines map[string]int
}

type shopState struct {
	variants map[string]*shopVariant
	carts    map[string]*shopCart
	coupons  map[string]*domain.Coupon
	orders   map[string]*domain.Order
	created  []string
	seq      int
}

func copyOrder(o *domain.Order) *domain.Order {
	cp := *o
	cp.Items = append([]domain.OrderItem(nil), o.Items...)
	return &cp
}

func (s *shopState) clone() *shopState {
	c := &shopState{
		variants: map[string]*shopVariant{}, carts: map[string]*shopCart{},
		coupons: map[string]*domain.Coupon{}, orders: map[string]*domain.Order{},
		created: append([]string(nil), s.created...), seq: s.seq,
	}
	for k, v := range s.variants {
		cp := *v
		c.variants[k] = &cp
	}
	for k, v := range s.carts {
		lines := map[string]int{}
		for id, q := range v.lines {
			lines[id] = q
		}
		c.carts[k] = &shopCart{id: v.id, lines: lines}
	}
	for k, v := range s.coupons {
		cp := *v
		c.coupons[k] = &cp
	}
	for k, v := range s.orders {
		c.orders[k] = copyOrder(v)
	}
	return c
}

type shopTx struct{ st *shopState }

func (t shopTx) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	snapshot := t.st.clone()
	if err := fn(ctx); err != nil {
		*t.st = *snapshot
		return err
	}
	return nil
}

type shopStock struct{ st *shopState }

func (s shopStock) LockVariants(_ context.Context, ids []string) ([]domain.OrderableVariant, error) {
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	out := []domain.OrderableVariant{}
	for _, id := range sorted {
		v, ok := s.st.variants[id]
		if !ok {
			continue
		}
		out = append(out, domain.OrderableVariant{
			VariantID: id, ProductID: v.productID, ProductName: v.name, Size: v.size, Color: v.color,
			SKU: v.sku, UnitPrice: v.price, Stock: v.stock, Available: v.available,
		})
	}
	return out, nil
}

func (s shopStock) Decrease(_ context.Context, variantID string, quantity int) error {
	v, ok := s.st.variants[variantID]
	if !ok || v.stock < quantity {
		return domain.ErrOutOfStock
	}
	v.stock -= quantity
	return nil
}

func (s shopStock) Increase(_ context.Context, variantID string, quantity int) error {
	v, ok := s.st.variants[variantID]
	if !ok {
		return domain.ErrNotFound
	}
	v.stock += quantity
	return nil
}

type shopCarts struct{ st *shopState }

func (c shopCarts) cartOf(userID string) *shopCart {
	cart := c.st.carts[userID]
	if cart == nil {
		c.st.seq++
		cart = &shopCart{id: fmt.Sprintf("cart-%d", c.st.seq), lines: map[string]int{}}
		c.st.carts[userID] = cart
	}
	return cart
}

func (c shopCarts) GetOrCreate(_ context.Context, userID string) (*domain.Cart, error) {
	cart := c.cartOf(userID)
	ids := make([]string, 0, len(cart.lines))
	for id := range cart.lines {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := []domain.CartItem{}
	for _, id := range ids {
		v, ok := c.st.variants[id]
		if !ok {
			continue
		}
		items = append(items, domain.CartItem{
			ID: "item-" + id, VariantID: id, ProductID: v.productID, ProductName: v.name, Size: v.size,
			Color: v.color, SKU: v.sku, UnitPrice: v.price, Stock: v.stock, Quantity: cart.lines[id],
			Available: v.available,
		})
	}
	return &domain.Cart{ID: cart.id, UserID: userID, Items: items}, nil
}

func (c shopCarts) AddItem(_ context.Context, cartID, variantID string, quantity int) error {
	for _, cart := range c.st.carts {
		if cart.id == cartID {
			cart.lines[variantID] += quantity
		}
	}
	return nil
}

func (c shopCarts) SetQuantity(context.Context, string, string, int) error { return nil }
func (c shopCarts) RemoveItem(context.Context, string, string) error       { return nil }
func (c shopCarts) Merge(context.Context, string, []domain.CartLine) error { return nil }
func (c shopCarts) DescribeLines(context.Context, []domain.CartLine) ([]domain.CartItem, error) {
	return nil, nil
}

func (c shopCarts) Clear(_ context.Context, cartID string) error {
	for _, cart := range c.st.carts {
		if cart.id == cartID {
			cart.lines = map[string]int{}
		}
	}
	return nil
}

type shopOrders struct{ st *shopState }

func (o shopOrders) Create(_ context.Context, order *domain.Order) error {
	o.st.seq++
	order.ID = fmt.Sprintf("order-%d", o.st.seq)
	order.CreatedAt = time.Date(2026, 12, 1, 12, o.st.seq, 0, 0, time.UTC)
	order.UpdatedAt = order.CreatedAt
	for i := range order.Items {
		order.Items[i].ID = fmt.Sprintf("oi-%d-%d", o.st.seq, i)
		order.Items[i].OrderID = order.ID
		order.Items[i].LineTotal = order.Items[i].UnitPrice * int64(order.Items[i].Quantity)
	}
	o.st.orders[order.ID] = copyOrder(order)
	o.st.created = append(o.st.created, order.ID)
	return nil
}

func (o shopOrders) FindByID(_ context.Context, id string) (*domain.Order, error) {
	order, ok := o.st.orders[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return copyOrder(order), nil
}

func (o shopOrders) List(_ context.Context, f domain.OrderFilter) (*domain.OrderPage, error) {
	matches := []domain.OrderSummary{}
	for i := len(o.st.created) - 1; i >= 0; i-- { // newest first
		order := o.st.orders[o.st.created[i]]
		if f.UserID != "" && order.UserID != f.UserID {
			continue
		}
		if f.Status != "" && string(order.Status) != f.Status {
			continue
		}
		count := 0
		for _, it := range order.Items {
			count += it.Quantity
		}
		matches = append(matches, domain.OrderSummary{
			ID: order.ID, UserID: order.UserID, UserEmail: order.UserID + "@example.com",
			Status: order.Status, Total: order.Total, ItemCount: count, CreatedAt: order.CreatedAt,
		})
	}
	page := &domain.OrderPage{Items: []domain.OrderSummary{}, Page: f.Page, PageSize: f.PageSize, Total: len(matches)}
	start := f.Offset()
	for i := start; i < len(matches) && i < start+f.PageSize; i++ {
		page.Items = append(page.Items, matches[i])
	}
	return page, nil
}

func (o shopOrders) UpdateStatus(_ context.Context, id string, from, to domain.OrderStatus) (bool, error) {
	order, ok := o.st.orders[id]
	if !ok || order.Status != from {
		return false, nil
	}
	order.Status = to
	return true, nil
}

type shopCoupons struct{ st *shopState }

func (c shopCoupons) Create(context.Context, *domain.Coupon) error { return nil }
func (c shopCoupons) FindByID(_ context.Context, id string) (*domain.Coupon, error) {
	for _, cp := range c.st.coupons {
		if cp.ID == id {
			copied := *cp
			return &copied, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (c shopCoupons) FindByCode(_ context.Context, code string) (*domain.Coupon, error) {
	for _, cp := range c.st.coupons {
		if strings.EqualFold(cp.Code, code) {
			copied := *cp
			return &copied, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (c shopCoupons) List(context.Context) ([]domain.Coupon, error)  { return nil, nil }
func (c shopCoupons) Update(context.Context, *domain.Coupon) error   { return nil }
func (c shopCoupons) SoftDelete(context.Context, string) error      { return nil }

func (c shopCoupons) IncrementUsage(_ context.Context, id string) (bool, error) {
	for _, cp := range c.st.coupons {
		if cp.ID == id && cp.Active && (cp.UsageLimit == nil || cp.UsedCount < *cp.UsageLimit) {
			cp.UsedCount++
			return true, nil
		}
	}
	return false, nil
}

func (c shopCoupons) DecrementUsage(_ context.Context, id string) error {
	for _, cp := range c.st.coupons {
		if cp.ID == id && cp.UsedCount > 0 {
			cp.UsedCount--
		}
	}
	return nil
}

// ---------- test environment ----------

type orderEnv struct {
	st  *shopState
	svc *usecase.OrderService
	now time.Time
}

func newOrderEnv() *orderEnv {
	st := &shopState{
		variants: map[string]*shopVariant{
			"v-red-m":  {productID: "p-dress", name: "Floral dress", size: "M", color: "Red", sku: "F-M-R", price: 1000000, stock: 5, available: true},
			"v-red-l":  {productID: "p-dress", name: "Floral dress", size: "L", color: "Red", sku: "F-L-R", price: 1500000, stock: 2, available: true},
			"v-top":    {productID: "p-top", name: "Silk top", size: "S", color: "Black", sku: "T-S-B", price: 800000, stock: 3, available: true},
			"v-hidden": {productID: "p-hidden", name: "Hidden dress", size: "M", color: "Blue", sku: "H-M-B", price: 900000, stock: 9, available: false},
		},
		carts: map[string]*shopCart{}, coupons: map[string]*domain.Coupon{}, orders: map[string]*domain.Order{},
	}
	e := &orderEnv{st: st, now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	e.svc = usecase.NewOrderService(shopTx{st}, shopCarts{st}, shopStock{st}, shopOrders{st}, shopCoupons{st}).
		WithClock(func() time.Time { return e.now })
	return e
}

func (e *orderEnv) putInCart(userID string, lines map[string]int) {
	cart := shopCarts{e.st}.cartOf(userID)
	for id, q := range lines {
		cart.lines[id] = q
	}
}

func (e *orderEnv) addCoupon(c domain.Coupon) *domain.Coupon {
	e.st.seq++
	c.ID = fmt.Sprintf("coupon-%d", e.st.seq)
	c.Active = true
	e.st.coupons[c.Code] = &c
	return e.st.coupons[c.Code]
}

func (e *orderEnv) stockOf(id string) int { return e.st.variants[id].stock }

func (e *orderEnv) couponUsed(code string) int { return e.st.coupons[code].UsedCount }

func (e *orderEnv) cartLines(userID string) map[string]int {
	if c := e.st.carts[userID]; c != nil {
		return c.lines
	}
	return map[string]int{}
}

func goodShipping() usecase.ShippingInput {
	return usecase.ShippingInput{
		Name: "Sara Ahmadi", Phone: "09123456789", City: "Hamedan",
		Address: "Bu-Ali street, no. 12", PostalCode: "6517123456",
	}
}

func (e *orderEnv) place(userID, coupon string) (*domain.Order, error) {
	return e.svc.Create(ctx, usecase.CreateOrderInput{UserID: userID, Shipping: goodShipping(), CouponCode: coupon})
}

// ---------- placing an order ----------

func TestOrderServiceTurnsTheCartIntoAnOrder(t *testing.T) {
	e := newOrderEnv()
	e.putInCart("user-1", map[string]int{"v-red-m": 2, "v-top": 1})

	order, err := e.place("user-1", "")

	require.NoError(t, err)
	assert.NotEmpty(t, order.ID)
	assert.Equal(t, domain.OrderPending, order.Status)
	assert.Equal(t, int64(2800000), order.Subtotal)
	assert.Equal(t, int64(0), order.DiscountAmount)
	assert.Equal(t, int64(2800000), order.Total)
	require.Len(t, order.Items, 2)
	items := map[string]domain.OrderItem{}
	for _, it := range order.Items {
		items[it.VariantID] = it
	}
	assert.Equal(t, "Floral dress", items["v-red-m"].ProductName)
	assert.Equal(t, int64(1000000), items["v-red-m"].UnitPrice)
	assert.Equal(t, int64(2000000), items["v-red-m"].LineTotal)
	assert.Equal(t, 3, e.stockOf("v-red-m"))
	assert.Equal(t, 2, e.stockOf("v-top"))
	assert.Empty(t, e.cartLines("user-1"), "the cart is emptied")
	assert.Len(t, e.st.orders, 1)
}

func TestOrderServiceTakesThePriceFromTheShopNotFromTheCart(t *testing.T) {
	e := newOrderEnv()
	e.putInCart("user-1", map[string]int{"v-red-m": 1})
	e.st.variants["v-red-m"].price = 1200000 // the shop changed the price after the item was added

	order, err := e.place("user-1", "")

	require.NoError(t, err)
	assert.Equal(t, int64(1200000), order.Items[0].UnitPrice)
	assert.Equal(t, int64(1200000), order.Total)
}

func TestOrderServiceRefusesAnEmptyCart(t *testing.T) {
	e := newOrderEnv()

	_, err := e.place("user-1", "")
	require.ErrorIs(t, err, domain.ErrEmptyCart)

	e.putInCart("user-2", map[string]int{"v-top": 1})
	_, err = e.place("user-2", "")
	require.NoError(t, err)
	_, err = e.place("user-2", "") // pressing the button a second time
	require.ErrorIs(t, err, domain.ErrEmptyCart)
	assert.Len(t, e.st.orders, 1)
}

func TestOrderServiceChecksTheShippingAddress(t *testing.T) {
	e := newOrderEnv()
	e.putInCart("user-1", map[string]int{"v-top": 1})

	_, err := e.svc.Create(ctx, usecase.CreateOrderInput{UserID: "user-1", Shipping: usecase.ShippingInput{
		Name: "A", Phone: "12345", City: "", Address: "x", PostalCode: "123",
	}})

	var invalid *domain.ValidationError
	require.ErrorAs(t, err, &invalid)
	for _, field := range []string{"name", "phone", "city", "address", "postalCode"} {
		assert.Contains(t, invalid.Fields, field)
	}
	assert.Equal(t, 3, e.stockOf("v-top"), "nothing was touched")
	assert.Equal(t, map[string]int{"v-top": 1}, e.cartLines("user-1"))
}

func TestOrderServiceAcceptsPersianDigitsAndPhonePrefixes(t *testing.T) {
	for phone, want := range map[string]string{
		"۰۹۱۲۳۴۵۶۷۸۹":       "09123456789",
		"0912 345 6789":     "09123456789",
		"+98 912 345 6789":  "09123456789",
		"0098-912-345-6789": "09123456789",
		"989123456789":      "09123456789",
	} {
		e := newOrderEnv()
		e.putInCart("user-1", map[string]int{"v-top": 1})
		in := goodShipping()
		in.Phone = phone
		in.PostalCode = "۶۵۱۷۱-۲۳۴۵۶"

		order, err := e.svc.Create(ctx, usecase.CreateOrderInput{UserID: "user-1", Shipping: in})

		require.NoError(t, err, phone)
		assert.Equal(t, want, order.Shipping.Phone, phone)
		assert.Equal(t, "6517123456", order.Shipping.PostalCode)
	}
}

func TestOrderServiceRejectsPhoneNumbersThatAreNotMobiles(t *testing.T) {
	for _, phone := range []string{"02112345678", "0812345678", "0912345678", "091234567890", "abcdefghijk", ""} {
		e := newOrderEnv()
		e.putInCart("user-1", map[string]int{"v-top": 1})
		in := goodShipping()
		in.Phone = phone

		_, err := e.svc.Create(ctx, usecase.CreateOrderInput{UserID: "user-1", Shipping: in})

		var invalid *domain.ValidationError
		require.ErrorAs(t, err, &invalid, phone)
		assert.Contains(t, invalid.Fields, "phone", phone)
	}
}

func TestOrderServiceReportsEveryStockProblemAndChangesNothing(t *testing.T) {
	e := newOrderEnv()
	e.putInCart("user-1", map[string]int{"v-red-l": 3, "v-hidden": 1, "v-red-m": 1}) // only 2 L in stock, one product hidden

	_, err := e.place("user-1", "")

	var stockErr *domain.StockError
	require.ErrorAs(t, err, &stockErr)
	require.ErrorIs(t, err, domain.ErrOutOfStock)
	require.Len(t, stockErr.Problems, 2)
	byVariant := map[string]domain.StockProblem{}
	for _, p := range stockErr.Problems {
		byVariant[p.VariantID] = p
	}
	assert.Equal(t, 3, byVariant["v-red-l"].Requested)
	assert.Equal(t, 2, byVariant["v-red-l"].InStock)
	assert.False(t, byVariant["v-red-l"].Unavailable)
	assert.True(t, byVariant["v-hidden"].Unavailable)

	assert.Equal(t, 5, e.stockOf("v-red-m"), "the good line did not take any stock")
	assert.Equal(t, 2, e.stockOf("v-red-l"))
	assert.Equal(t, map[string]int{"v-red-l": 3, "v-hidden": 1, "v-red-m": 1}, e.cartLines("user-1"), "the cart is kept")
	assert.Empty(t, e.st.orders)
}

// ---------- coupons ----------

func TestOrderServiceAppliesAPercentCoupon(t *testing.T) {
	e := newOrderEnv()
	e.addCoupon(domain.Coupon{Code: "SPRING10", Type: domain.CouponPercent, Value: 10, MinPurchase: 500000, UsageLimit: ptrInt(5)})
	e.putInCart("user-1", map[string]int{"v-red-m": 2})

	order, err := e.place("user-1", " spring10 ")

	require.NoError(t, err)
	assert.Equal(t, int64(2000000), order.Subtotal)
	assert.Equal(t, int64(200000), order.DiscountAmount)
	assert.Equal(t, int64(1800000), order.Total)
	require.NotNil(t, order.CouponCode)
	assert.Equal(t, "SPRING10", *order.CouponCode)
	assert.Equal(t, 1, e.couponUsed("SPRING10"))
}

func TestOrderServiceCouponProblemsRollBackEverything(t *testing.T) {
	past := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		coupon *domain.Coupon
		code   string
		want   error
	}{
		{"unknown code", nil, "NOPE", domain.ErrCouponInvalid},
		{"switched off", &domain.Coupon{Code: "OFF", Type: domain.CouponFixed, Value: 1000, Active: false}, "OFF", domain.ErrCouponInvalid},
		{"expired", &domain.Coupon{Code: "OLD", Type: domain.CouponFixed, Value: 1000, ExpiresAt: &past}, "OLD", domain.ErrCouponExpired},
		{"below the minimum", &domain.Coupon{Code: "BIG", Type: domain.CouponFixed, Value: 1000, MinPurchase: 5000000}, "BIG", domain.ErrCouponMinPurchase},
		{"used up", &domain.Coupon{Code: "USED", Type: domain.CouponFixed, Value: 1000, UsageLimit: ptrInt(1), UsedCount: 1}, "USED", domain.ErrCouponExhausted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newOrderEnv()
			if tc.coupon != nil {
				c := e.addCoupon(*tc.coupon)
				c.Active = tc.coupon.Active || tc.name != "switched off"
			}
			e.putInCart("user-1", map[string]int{"v-red-m": 1})

			_, err := e.place("user-1", tc.code)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, 5, e.stockOf("v-red-m"), "stock was given back")
			assert.Equal(t, map[string]int{"v-red-m": 1}, e.cartLines("user-1"))
			assert.Empty(t, e.st.orders)
		})
	}
}

// ---------- cancelling ----------

func TestCustomerCancelGivesStockAndCouponBackOnlyOnce(t *testing.T) {
	e := newOrderEnv()
	e.addCoupon(domain.Coupon{Code: "SPRING10", Type: domain.CouponPercent, Value: 10, UsageLimit: ptrInt(5)})
	e.putInCart("user-1", map[string]int{"v-red-m": 2, "v-top": 1})
	order, err := e.place("user-1", "SPRING10")
	require.NoError(t, err)
	require.Equal(t, 3, e.stockOf("v-red-m"))
	require.Equal(t, 1, e.couponUsed("SPRING10"))

	cancelled, err := e.svc.Cancel(ctx, "user-1", order.ID)

	require.NoError(t, err)
	assert.Equal(t, domain.OrderCancelled, cancelled.Status)
	assert.Equal(t, 5, e.stockOf("v-red-m"))
	assert.Equal(t, 3, e.stockOf("v-top"))
	assert.Equal(t, 0, e.couponUsed("SPRING10"))

	_, err = e.svc.Cancel(ctx, "user-1", order.ID)
	require.ErrorIs(t, err, domain.ErrInvalidStatusChange)
	assert.Equal(t, 5, e.stockOf("v-red-m"), "a second cancel does not add stock again")
	assert.Equal(t, 0, e.couponUsed("SPRING10"))
}

func TestCustomerCannotCancelSomeoneElsesOrder(t *testing.T) {
	e := newOrderEnv()
	e.putInCart("user-1", map[string]int{"v-top": 1})
	order, err := e.place("user-1", "")
	require.NoError(t, err)

	_, err = e.svc.Cancel(ctx, "user-2", order.ID)

	require.ErrorIs(t, err, domain.ErrNotFound)
	assert.Equal(t, domain.OrderPending, e.st.orders[order.ID].Status)
	assert.Equal(t, 2, e.stockOf("v-top"))
}

func TestShippedAndDeliveredOrdersCannotBeCancelled(t *testing.T) {
	for _, status := range []domain.OrderStatus{domain.OrderShipped, domain.OrderDelivered} {
		e := newOrderEnv()
		e.putInCart("user-1", map[string]int{"v-top": 1})
		order, err := e.place("user-1", "")
		require.NoError(t, err)
		e.st.orders[order.ID].Status = status

		_, err = e.svc.Cancel(ctx, "user-1", order.ID)

		require.ErrorIs(t, err, domain.ErrInvalidStatusChange, string(status))
		assert.Equal(t, 2, e.stockOf("v-top"))
	}
}

// ---------- admin status changes ----------

func TestAdminMovesAnOrderThroughTheStatuses(t *testing.T) {
	e := newOrderEnv()
	e.putInCart("user-1", map[string]int{"v-top": 1})
	order, err := e.place("user-1", "")
	require.NoError(t, err)

	for _, next := range []domain.OrderStatus{domain.OrderConfirmed, domain.OrderShipped, domain.OrderDelivered} {
		got, err := e.svc.SetStatus(ctx, order.ID, next)
		require.NoError(t, err, string(next))
		assert.Equal(t, next, got.Status)
	}
	_, err = e.svc.SetStatus(ctx, order.ID, domain.OrderCancelled)
	require.ErrorIs(t, err, domain.ErrInvalidStatusChange, "delivered is final")
}

func TestAdminCannotSkipOrGoBack(t *testing.T) {
	e := newOrderEnv()
	e.putInCart("user-1", map[string]int{"v-top": 1})
	order, err := e.place("user-1", "")
	require.NoError(t, err)

	for _, bad := range []domain.OrderStatus{domain.OrderShipped, domain.OrderDelivered, domain.OrderPending, "weird", ""} {
		_, err := e.svc.SetStatus(ctx, order.ID, bad)
		require.ErrorIs(t, err, domain.ErrInvalidStatusChange, string(bad))
	}
	assert.Equal(t, domain.OrderPending, e.st.orders[order.ID].Status)

	_, err = e.svc.SetStatus(ctx, "no-such-order", domain.OrderConfirmed)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestAdminCancelFromConfirmedGivesStockBack(t *testing.T) {
	e := newOrderEnv()
	e.putInCart("user-1", map[string]int{"v-red-m": 2})
	order, err := e.place("user-1", "")
	require.NoError(t, err)
	_, err = e.svc.SetStatus(ctx, order.ID, domain.OrderConfirmed)
	require.NoError(t, err)

	_, err = e.svc.SetStatus(ctx, order.ID, domain.OrderCancelled)

	require.NoError(t, err)
	assert.Equal(t, 5, e.stockOf("v-red-m"))
}

// ---------- reading ----------

func TestCustomersOnlySeeTheirOwnOrders(t *testing.T) {
	e := newOrderEnv()
	e.putInCart("user-1", map[string]int{"v-top": 1})
	mine, err := e.place("user-1", "")
	require.NoError(t, err)
	e.putInCart("user-2", map[string]int{"v-top": 1})
	theirs, err := e.place("user-2", "")
	require.NoError(t, err)

	list, err := e.svc.ListMine(ctx, "user-1", "", 0, 0)
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	assert.Equal(t, mine.ID, list.Items[0].ID)
	assert.Equal(t, 20, list.PageSize)

	got, err := e.svc.GetMine(ctx, "user-1", mine.ID)
	require.NoError(t, err)
	assert.Equal(t, mine.ID, got.ID)
	_, err = e.svc.GetMine(ctx, "user-1", theirs.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestOrderListsCanBeFilteredAndPaged(t *testing.T) {
	e := newOrderEnv()
	ids := []string{}
	for i := 0; i < 3; i++ {
		e.putInCart("user-1", map[string]int{"v-top": 1})
		o, err := e.place("user-1", "")
		require.NoError(t, err)
		ids = append(ids, o.ID)
	}
	_, err := e.svc.SetStatus(ctx, ids[0], domain.OrderConfirmed)
	require.NoError(t, err)

	all, err := e.svc.ListAll(ctx, domain.OrderFilter{PageSize: 500})
	require.NoError(t, err)
	assert.Equal(t, 3, all.Total)
	assert.Equal(t, 50, all.PageSize, "page size is capped")
	assert.Equal(t, ids[2], all.Items[0].ID, "newest first")

	confirmed, err := e.svc.ListAll(ctx, domain.OrderFilter{Status: "confirmed"})
	require.NoError(t, err)
	assert.Equal(t, 1, confirmed.Total)

	page2, err := e.svc.ListAll(ctx, domain.OrderFilter{Page: 2, PageSize: 2})
	require.NoError(t, err)
	assert.Len(t, page2.Items, 1)
	assert.Equal(t, 3, page2.Total)

	adminGot, err := e.svc.Get(ctx, ids[1])
	require.NoError(t, err)
	assert.Equal(t, ids[1], adminGot.ID)
	_, err = e.svc.Get(ctx, "nope")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

