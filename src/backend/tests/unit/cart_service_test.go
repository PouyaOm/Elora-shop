package unit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

// ---------- fakes that behave like the real repositories ----------

type fakeUserCart struct {
	id  string
	qty map[string]int
}

type fakeCartRepo struct {
	catalog map[string]domain.CartItem // variant id -> product data
	users   map[string]*fakeUserCart
	n       int
}

func (f *fakeCartRepo) describe(qty map[string]int) []domain.CartItem {
	ids := make([]string, 0, len(qty))
	for id := range qty {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []domain.CartItem{}
	for _, id := range ids {
		d, ok := f.catalog[id]
		if !ok {
			continue
		}
		d.VariantID, d.ID, d.Quantity = id, "item-"+id, qty[id]
		out = append(out, d)
	}
	return out
}

func (f *fakeCartRepo) byID(cartID string) *fakeUserCart {
	for _, c := range f.users {
		if c.id == cartID {
			return c
		}
	}
	return nil
}

func (f *fakeCartRepo) GetOrCreate(_ context.Context, userID string) (*domain.Cart, error) {
	c := f.users[userID]
	if c == nil {
		f.n++
		c = &fakeUserCart{id: fmt.Sprintf("cart-%d", f.n), qty: map[string]int{}}
		f.users[userID] = c
	}
	return &domain.Cart{ID: c.id, UserID: userID, Items: f.describe(c.qty)}, nil
}

func (f *fakeCartRepo) AddItem(_ context.Context, cartID, variantID string, quantity int) error {
	d, ok := f.catalog[variantID]
	if !ok || !d.Available {
		return domain.ErrNotFound
	}
	c := f.byID(cartID)
	c.qty[variantID] = min(c.qty[variantID]+quantity, 100)
	return nil
}

func (f *fakeCartRepo) SetQuantity(_ context.Context, cartID, variantID string, quantity int) error {
	c := f.byID(cartID)
	if _, ok := c.qty[variantID]; !ok {
		return domain.ErrNotFound
	}
	c.qty[variantID] = quantity
	return nil
}

func (f *fakeCartRepo) RemoveItem(_ context.Context, cartID, variantID string) error {
	c := f.byID(cartID)
	if _, ok := c.qty[variantID]; !ok {
		return domain.ErrNotFound
	}
	delete(c.qty, variantID)
	return nil
}

func (f *fakeCartRepo) Clear(_ context.Context, cartID string) error {
	f.byID(cartID).qty = map[string]int{}
	return nil
}

func (f *fakeCartRepo) Merge(_ context.Context, cartID string, lines []domain.CartLine) error {
	c := f.byID(cartID)
	sum := map[string]int{}
	for _, l := range lines {
		d, ok := f.catalog[l.VariantID]
		if ok && d.Available && l.Quantity > 0 {
			sum[l.VariantID] += l.Quantity
		}
	}
	for id, q := range sum {
		c.qty[id] = min(c.qty[id]+q, 100)
	}
	return nil
}

func (f *fakeCartRepo) DescribeLines(_ context.Context, lines []domain.CartLine) ([]domain.CartItem, error) {
	qty := map[string]int{}
	for _, l := range lines {
		qty[l.VariantID] = l.Quantity
	}
	return f.describe(qty), nil
}

type fakeGuestCarts struct {
	carts    map[string]map[string]int
	maxLines int
	failClear bool
}

func (g *fakeGuestCarts) Get(_ context.Context, token string) ([]domain.CartLine, error) {
	ids := make([]string, 0)
	for id := range g.carts[token] {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	lines := make([]domain.CartLine, 0, len(ids))
	for _, id := range ids {
		lines = append(lines, domain.CartLine{VariantID: id, Quantity: g.carts[token][id]})
	}
	return lines, nil
}

func (g *fakeGuestCarts) Add(_ context.Context, token, variantID string, quantity int) error {
	if g.carts[token] == nil {
		g.carts[token] = map[string]int{}
	}
	cart := g.carts[token]
	if _, ok := cart[variantID]; !ok && len(cart) >= g.maxLines {
		return domain.ErrCartFull
	}
	cart[variantID] = min(cart[variantID]+quantity, 100)
	return nil
}

func (g *fakeGuestCarts) Set(_ context.Context, token, variantID string, quantity int) error {
	if _, ok := g.carts[token][variantID]; !ok {
		return domain.ErrNotFound
	}
	g.carts[token][variantID] = quantity
	return nil
}

func (g *fakeGuestCarts) Remove(_ context.Context, token, variantID string) error {
	if _, ok := g.carts[token][variantID]; !ok {
		return domain.ErrNotFound
	}
	delete(g.carts[token], variantID)
	return nil
}

func (g *fakeGuestCarts) Clear(_ context.Context, token string) error {
	if g.failClear {
		return errors.New("redis is down")
	}
	delete(g.carts, token)
	return nil
}

// ---------- environment ----------

type cartEnv struct {
	repo   *fakeCartRepo
	guests *fakeGuestCarts
	svc    *usecase.CartService
}

func newCartEnv() *cartEnv {
	e := &cartEnv{
		repo: &fakeCartRepo{
			users: map[string]*fakeUserCart{},
			catalog: map[string]domain.CartItem{
				"v-red-m":  {ProductName: "Floral dress", Size: "M", Color: "Red", UnitPrice: 1000000, Stock: 5, Available: true},
				"v-red-l":  {ProductName: "Floral dress", Size: "L", Color: "Red", UnitPrice: 1500000, Stock: 2, Available: true},
				"v-sold":   {ProductName: "Silk top", Size: "S", Color: "Black", UnitPrice: 800000, Stock: 0, Available: true},
				"v-hidden": {ProductName: "Hidden dress", Size: "M", Color: "Blue", UnitPrice: 900000, Stock: 9, Available: false},
			},
		},
		guests: &fakeGuestCarts{carts: map[string]map[string]int{}, maxLines: usecase.MaxCartLines},
	}
	e.svc = usecase.NewCartService(e.repo, e.guests, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return e
}

var (
	ctx    = context.Background()
	asUser = usecase.CartOwner{UserID: "user-1"}
)

func quantities(v *usecase.CartView) map[string]int {
	out := map[string]int{}
	for _, it := range v.Cart.Items {
		out[it.VariantID] = it.Quantity
	}
	return out
}

// ---------- guests ----------

func TestCartOfAVisitorWithoutATokenIsEmptyAndCreatesNothing(t *testing.T) {
	e := newCartEnv()

	view, err := e.svc.Get(ctx, usecase.CartOwner{})

	require.NoError(t, err)
	assert.Empty(t, view.Cart.Items)
	assert.NotNil(t, view.Cart.Items)
	assert.Empty(t, view.GuestToken)
	assert.Empty(t, e.guests.carts)
}

func TestFirstAddCreatesAGuestToken(t *testing.T) {
	e := newCartEnv()

	view, err := e.svc.AddItem(ctx, usecase.CartOwner{}, "v-red-m", 2)

	require.NoError(t, err)
	assert.True(t, usecase.ValidGuestToken(view.GuestToken))
	assert.Equal(t, map[string]int{"v-red-m": 2}, quantities(view))
	assert.Equal(t, int64(2000000), view.Cart.Subtotal())
	assert.Equal(t, 2, view.Cart.ItemCount())
}

func TestGuestTokensAreUnique(t *testing.T) {
	e := newCartEnv()

	first, err := e.svc.AddItem(ctx, usecase.CartOwner{}, "v-red-m", 1)
	require.NoError(t, err)
	second, err := e.svc.AddItem(ctx, usecase.CartOwner{}, "v-red-m", 1)
	require.NoError(t, err)

	assert.NotEqual(t, first.GuestToken, second.GuestToken)
}

func TestAddingAgainSumsTheQuantity(t *testing.T) {
	e := newCartEnv()
	first, err := e.svc.AddItem(ctx, usecase.CartOwner{}, "v-red-m", 2)
	require.NoError(t, err)
	guest := usecase.CartOwner{GuestToken: first.GuestToken}

	view, err := e.svc.AddItem(ctx, guest, "v-red-m", 2)

	require.NoError(t, err)
	assert.Equal(t, first.GuestToken, view.GuestToken)
	assert.Equal(t, map[string]int{"v-red-m": 4}, quantities(view))
}

func TestAddingMoreThanTheStockIsRefused(t *testing.T) {
	e := newCartEnv()
	guest := usecase.CartOwner{GuestToken: "g-token"}

	_, err := e.svc.AddItem(ctx, guest, "v-red-l", 3) // only 2 in stock
	require.ErrorIs(t, err, domain.ErrOutOfStock)

	_, err = e.svc.AddItem(ctx, guest, "v-red-l", 2)
	require.NoError(t, err)
	_, err = e.svc.AddItem(ctx, guest, "v-red-l", 1) // 2 + 1 > 2
	require.ErrorIs(t, err, domain.ErrOutOfStock)
}

func TestSoldOutItemCannotBeAdded(t *testing.T) {
	e := newCartEnv()

	_, err := e.svc.AddItem(ctx, asUser, "v-sold", 1)

	require.ErrorIs(t, err, domain.ErrOutOfStock)
}

func TestUnknownOrHiddenItemsAreNotFound(t *testing.T) {
	e := newCartEnv()

	for _, id := range []string{"v-hidden", "does-not-exist"} {
		_, err := e.svc.AddItem(ctx, asUser, id, 1)
		require.ErrorIs(t, err, domain.ErrNotFound, id)
	}
}

func TestQuantityMustBeBetweenOneAndAHundred(t *testing.T) {
	e := newCartEnv()

	for _, q := range []int{0, -1, 101} {
		_, err := e.svc.AddItem(ctx, asUser, "v-red-m", q)
		require.ErrorIs(t, err, domain.ErrInvalidQuantity, q)
		_, err = e.svc.SetQuantity(ctx, asUser, "v-red-m", q)
		require.ErrorIs(t, err, domain.ErrInvalidQuantity, q)
	}
}

func TestCartHoldsAtMostFiftyDifferentVariants(t *testing.T) {
	for _, owner := range []usecase.CartOwner{asUser, {GuestToken: "g-token"}} {
		e := newCartEnv()
		for i := 0; i < usecase.MaxCartLines; i++ {
			id := fmt.Sprintf("bulk-%d", i)
			e.repo.catalog[id] = domain.CartItem{ProductName: id, UnitPrice: 1000, Stock: 5, Available: true}
			_, err := e.svc.AddItem(ctx, owner, id, 1)
			require.NoError(t, err)
		}

		_, err := e.svc.AddItem(ctx, owner, "v-red-m", 1)
		require.ErrorIs(t, err, domain.ErrCartFull)

		// More of a variant that is already in the cart is still fine.
		_, err = e.svc.AddItem(ctx, owner, "bulk-0", 1)
		require.NoError(t, err)
	}
}

// ---------- set, remove, clear (guest and user behave the same) ----------

func TestSetQuantityRemoveAndClear(t *testing.T) {
	for name, owner := range map[string]usecase.CartOwner{"user": asUser, "guest": {GuestToken: "g-token"}} {
		t.Run(name, func(t *testing.T) {
			e := newCartEnv()
			_, err := e.svc.AddItem(ctx, owner, "v-red-m", 1)
			require.NoError(t, err)
			_, err = e.svc.AddItem(ctx, owner, "v-red-l", 1)
			require.NoError(t, err)

			view, err := e.svc.SetQuantity(ctx, owner, "v-red-m", 4)
			require.NoError(t, err)
			assert.Equal(t, 4, quantities(view)["v-red-m"])

			_, err = e.svc.SetQuantity(ctx, owner, "v-red-m", 6) // stock is 5
			require.ErrorIs(t, err, domain.ErrOutOfStock)
			_, err = e.svc.SetQuantity(ctx, owner, "v-sold", 1)
			require.ErrorIs(t, err, domain.ErrNotFound, "it is not in the cart")

			view, err = e.svc.RemoveItem(ctx, owner, "v-red-l")
			require.NoError(t, err)
			assert.Equal(t, map[string]int{"v-red-m": 4}, quantities(view))
			_, err = e.svc.RemoveItem(ctx, owner, "v-red-l")
			require.ErrorIs(t, err, domain.ErrNotFound)

			view, err = e.svc.Clear(ctx, owner)
			require.NoError(t, err)
			assert.Empty(t, view.Cart.Items)
		})
	}
}

func TestChangingACartThatDoesNotExistIsNotFound(t *testing.T) {
	e := newCartEnv()
	nobody := usecase.CartOwner{}

	_, err := e.svc.SetQuantity(ctx, nobody, "v-red-m", 1)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = e.svc.RemoveItem(ctx, nobody, "v-red-m")
	require.ErrorIs(t, err, domain.ErrNotFound)

	view, err := e.svc.Clear(ctx, nobody)
	require.NoError(t, err)
	assert.Empty(t, view.Cart.Items)
}

func TestUnavailableItemStaysVisibleButIsNotCounted(t *testing.T) {
	e := newCartEnv()
	_, err := e.svc.AddItem(ctx, asUser, "v-red-m", 2)
	require.NoError(t, err)
	e.repo.users["user-1"].qty["v-hidden"] = 3 // the product was hidden after it was added

	view, err := e.svc.Get(ctx, asUser)

	require.NoError(t, err)
	assert.Len(t, view.Cart.Items, 2)
	assert.Equal(t, int64(2000000), view.Cart.Subtotal())
	assert.Equal(t, 2, view.Cart.ItemCount())
	_, err = e.svc.SetQuantity(ctx, asUser, "v-hidden", 1)
	require.ErrorIs(t, err, domain.ErrOutOfStock, "an unavailable line can only be removed")
	_, err = e.svc.RemoveItem(ctx, asUser, "v-hidden")
	require.NoError(t, err)
}

// ---------- merge on login ----------

func TestMergeMovesTheGuestCartIntoTheUserCart(t *testing.T) {
	e := newCartEnv()
	_, err := e.svc.AddItem(ctx, asUser, "v-red-m", 1)
	require.NoError(t, err)
	e.guests.carts["g-token"] = map[string]int{"v-red-m": 2, "v-red-l": 1, "v-hidden": 1, "does-not-exist": 4}

	view, err := e.svc.Merge(ctx, "user-1", "g-token")

	require.NoError(t, err)
	assert.Equal(t, map[string]int{"v-red-m": 3, "v-red-l": 1}, quantities(view))
	assert.Empty(t, view.GuestToken)
	assert.Empty(t, e.guests.carts, "the guest cart is deleted")
}

func TestMergeWithoutAGuestCartJustReturnsTheUserCart(t *testing.T) {
	e := newCartEnv()
	_, err := e.svc.AddItem(ctx, asUser, "v-red-m", 1)
	require.NoError(t, err)

	view, err := e.svc.Merge(ctx, "user-1", "")

	require.NoError(t, err)
	assert.Equal(t, map[string]int{"v-red-m": 1}, quantities(view))
}

func TestMergeSucceedsEvenIfTheGuestCartCannotBeDeleted(t *testing.T) {
	e := newCartEnv()
	e.guests.carts["g-token"] = map[string]int{"v-red-m": 2}
	e.guests.failClear = true

	view, err := e.svc.Merge(ctx, "user-1", "g-token")

	require.NoError(t, err)
	assert.Equal(t, map[string]int{"v-red-m": 2}, quantities(view))
}

func TestMergeOfAnEmptyOrUnknownTokenChangesNothing(t *testing.T) {
	e := newCartEnv()

	view, err := e.svc.Merge(ctx, "user-1", "unknown-token")

	require.NoError(t, err)
	assert.Empty(t, view.Cart.Items)
}

// ---------- tokens ----------

func TestValidGuestToken(t *testing.T) {
	good := "0123456789abcdefghijklmnopqrstuvwxyzABCDEFG"
	require.Len(t, good, 43)

	assert.True(t, usecase.ValidGuestToken(good))
	assert.True(t, usecase.ValidGuestToken(strings.Repeat("-_", 21)+"-"))
	assert.False(t, usecase.ValidGuestToken(good+"x"), "too long")
	assert.False(t, usecase.ValidGuestToken(good[:42]), "too short")
	assert.False(t, usecase.ValidGuestToken(""))
	assert.False(t, usecase.ValidGuestToken(good[:42]+"*"), "bad character")
	assert.False(t, usecase.ValidGuestToken(good[:42]+"\n"), "control character")
}
