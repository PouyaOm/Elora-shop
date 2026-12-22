package integration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

func TestDescribeLinesGivesPriceStockThumbnailAndAvailability(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	p := s.product(t, "Floral dress", domain.ProductActive) // base price 1,000,000
	plain := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	special := s.variantWithPrice(t, p.ID, "L", "Red", "F-L-R", 2, ptrPrice(1500000))
	require.NoError(t, s.catalog.images.Add(ctx, &domain.ProductImage{ProductID: p.ID, FilePath: "products/p/1.jpg"}))
	hidden := s.product(t, "Hidden dress", domain.ProductHidden)
	inHidden := s.catalog.variant(t, hidden.ID, "M", "Blue", "H-M-B", 3)

	items, err := s.carts.DescribeLines(ctx, []domain.CartLine{
		{VariantID: plain.ID, Quantity: 2},
		{VariantID: special.ID, Quantity: 1},
		{VariantID: inHidden.ID, Quantity: 4},
		{VariantID: ghostID, Quantity: 1},
	})

	require.NoError(t, err)
	require.Len(t, items, 3, "unknown variants are left out")
	bySKU := map[string]domain.CartItem{}
	for _, it := range items {
		bySKU[it.SKU] = it
	}
	assert.Equal(t, int64(1000000), bySKU["F-M-R"].UnitPrice)
	assert.Equal(t, 2, bySKU["F-M-R"].Quantity)
	assert.Equal(t, 5, bySKU["F-M-R"].Stock)
	assert.True(t, bySKU["F-M-R"].Available)
	assert.Equal(t, "products/p/1.jpg", bySKU["F-M-R"].Thumbnail)
	assert.Equal(t, plain.ID, bySKU["F-M-R"].ID, "there is no cart row, so the variant id is used")
	assert.Equal(t, int64(1500000), bySKU["F-L-R"].UnitPrice)
	assert.False(t, bySKU["H-M-B"].Available)
	assert.Equal(t, "", bySKU["H-M-B"].Thumbnail)
	assert.Equal(t, "Floral dress", bySKU["F-M-R"].ProductName)
}

func TestDescribeLinesWithNoLinesIsEmpty(t *testing.T) {
	s := newShop(t)

	items, err := s.carts.DescribeLines(context.Background(), nil)

	require.NoError(t, err)
	assert.NotNil(t, items)
	assert.Empty(t, items)
}

func TestCartItemsOfAUserCartShowTheThumbnail(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	require.NoError(t, s.catalog.images.Add(ctx, &domain.ProductImage{ProductID: p.ID, FilePath: "products/p/first.jpg"}))
	require.NoError(t, s.catalog.images.Add(ctx, &domain.ProductImage{ProductID: p.ID, FilePath: "products/p/second.jpg"}))
	cart, err := s.carts.GetOrCreate(ctx, u.ID)
	require.NoError(t, err)
	require.NoError(t, s.carts.AddItem(ctx, cart.ID, v.ID, 1))

	got, err := s.carts.GetOrCreate(ctx, u.ID)

	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	assert.Equal(t, "products/p/first.jpg", got.Items[0].Thumbnail)
}
