package integration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

func TestCartGetOrCreateReturnsTheSameCart(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")

	first, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	second, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)

	assert.Equal(t, first.ID, second.ID)
	assert.NotNil(t, first.Items)
	assert.Empty(t, first.Items)
}

func TestCartForUnknownUserIsNotFound(t *testing.T) {
	s := newShop(t)

	_, err := s.carts.GetOrCreate(context.Background(), ghostID)

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestCartAddItemSumsQuantityAndCapsAtHundred(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	cart, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)

	require.NoError(t, s.carts.AddItem(ctx, cart.ID, v.ID, 2))
	require.NoError(t, s.carts.AddItem(ctx, cart.ID, v.ID, 3))
	got, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	assert.Equal(t, 5, got.Items[0].Quantity)

	require.NoError(t, s.carts.AddItem(ctx, cart.ID, v.ID, 500))
	got, err = s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, 100, got.Items[0].Quantity)
}

func TestCartRejectsUnavailableVariants(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	cart, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)

	hidden := s.product(t, "Hidden dress", domain.ProductHidden)
	inHidden := s.catalog.variant(t, hidden.ID, "M", "Blue", "H-M-B", 3)
	active := s.product(t, "Silk top", domain.ProductActive)
	deleted := s.catalog.variant(t, active.ID, "S", "Black", "S-S-B", 4)
	require.NoError(t, s.catalog.variants.SoftDelete(ctx, active.ID, deleted.ID))

	for _, id := range []string{inHidden.ID, deleted.ID, ghostID} {
		err := s.carts.AddItem(ctx, cart.ID, id, 1)
		require.ErrorIs(t, err, domain.ErrNotFound, id)
	}
}

func TestCartItemsShowPriceAndAvailability(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive) // base price 1,000,000
	plain := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	price := int64(1500000)
	special := &domain.Variant{ProductID: p.ID, Size: "L", Color: "Red", SKU: "F-L-R", Price: &price, Stock: 2}
	require.NoError(t, s.catalog.variants.Create(ctx, special))
	cart, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	require.NoError(t, s.carts.AddItem(ctx, cart.ID, plain.ID, 2))
	require.NoError(t, s.carts.AddItem(ctx, cart.ID, special.ID, 1))

	got, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)

	bySKU := map[string]domain.CartItem{}
	for _, it := range got.Items {
		bySKU[it.SKU] = it
	}
	assert.Equal(t, int64(1000000), bySKU["F-M-R"].UnitPrice)
	assert.Equal(t, int64(1500000), bySKU["F-L-R"].UnitPrice)
	assert.Equal(t, 2, bySKU["F-L-R"].Stock)
	assert.Equal(t, "Floral dress", bySKU["F-M-R"].ProductName)
	assert.Equal(t, int64(3500000), got.Subtotal())

	// Hiding the product afterwards keeps the item in the cart but marks it unavailable.
	p.Status = domain.ProductHidden
	require.NoError(t, s.catalog.products.Update(ctx, p))
	got, err = s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	for _, it := range got.Items {
		assert.False(t, it.Available, it.SKU)
	}
	assert.Equal(t, int64(0), got.Subtotal())
}

func TestCartSetRemoveAndClear(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v1 := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	v2 := s.catalog.variant(t, p.ID, "L", "Red", "F-L-R", 5)
	cart, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	require.NoError(t, s.carts.AddItem(ctx, cart.ID, v1.ID, 1))
	require.NoError(t, s.carts.AddItem(ctx, cart.ID, v2.ID, 1))

	require.NoError(t, s.carts.SetQuantity(ctx, cart.ID, v1.ID, 7))
	require.ErrorIs(t, s.carts.SetQuantity(ctx, cart.ID, ghostID, 1), domain.ErrNotFound)
	require.Error(t, s.carts.SetQuantity(ctx, cart.ID, v1.ID, 0)) // the table only allows 1 to 100

	require.NoError(t, s.carts.RemoveItem(ctx, cart.ID, v2.ID))
	require.ErrorIs(t, s.carts.RemoveItem(ctx, cart.ID, v2.ID), domain.ErrNotFound)

	got, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	assert.Equal(t, 7, got.Items[0].Quantity)

	require.NoError(t, s.carts.Clear(ctx, cart.ID))
	got, err = s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Items)
}

func TestCartMergeSumsDuplicatesAndSkipsInvalidLines(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v1 := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	v2 := s.catalog.variant(t, p.ID, "L", "Red", "F-L-R", 5)
	gone := s.catalog.variant(t, p.ID, "S", "Red", "F-S-R", 5)
	require.NoError(t, s.catalog.variants.SoftDelete(ctx, p.ID, gone.ID))
	cart, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)

	err = s.carts.Merge(ctx, cart.ID, []domain.CartLine{
		{VariantID: v1.ID, Quantity: 1},
		{VariantID: v1.ID, Quantity: 2}, // same variant twice: summed
		{VariantID: v2.ID, Quantity: 4},
		{VariantID: gone.ID, Quantity: 1}, // deleted: skipped
		{VariantID: ghostID, Quantity: 1}, // unknown: skipped
		{VariantID: v2.ID, Quantity: 0},   // not positive: skipped
	})
	require.NoError(t, err)

	got, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	quantities := map[string]int{}
	for _, it := range got.Items {
		quantities[it.SKU] = it.Quantity
	}
	assert.Equal(t, map[string]int{"F-M-R": 3, "F-L-R": 4}, quantities)

	// Merging again adds on top, never above 100.
	require.NoError(t, s.carts.Merge(ctx, cart.ID, []domain.CartLine{{VariantID: v1.ID, Quantity: 98}}))
	got, err = s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	for _, it := range got.Items {
		if it.SKU == "F-M-R" {
			assert.Equal(t, 100, it.Quantity)
		}
	}
}

func TestCartMergeWithNoLinesDoesNothing(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	cart, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)

	require.NoError(t, s.carts.Merge(ctx, cart.ID, nil))
}
