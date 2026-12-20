package integration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository/postgres"
)

func newStore(t *testing.T) (*shop, *postgres.StoreRepository) {
	s := newShop(t)
	return s, postgres.NewStoreRepository(s.pool)
}

func ptrPrice(n int64) *int64 { return &n }

func listNames(items []domain.StoreProduct) []string {
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.Name)
	}
	return names
}

func (s *shop) variantWithPrice(t *testing.T, productID, size, color, sku string, stock int, p *int64) *domain.Variant {
	v := &domain.Variant{ProductID: productID, Size: size, Color: color, SKU: sku, Stock: stock, Price: p}
	require.NoError(t, s.catalog.variants.Create(context.Background(), v))
	return v
}

func withDefaults(f domain.StoreFilter) domain.StoreFilter {
	if f.Page == 0 {
		f.Page = 1
	}
	if f.PageSize == 0 {
		f.PageSize = 20
	}
	if f.Sort == "" {
		f.Sort = domain.SortNewest
	}
	return f
}

func TestStoreListsOnlySellableProducts(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)

	visible := s.product(t, "Floral dress", domain.ProductActive)
	s.catalog.variant(t, visible.ID, "M", "Red", "V-1", 5)
	hidden := s.product(t, "Hidden dress", domain.ProductHidden)
	s.catalog.variant(t, hidden.ID, "M", "Red", "H-1", 5)
	s.product(t, "Dress without variants", domain.ProductActive)
	deleted := s.product(t, "Deleted dress", domain.ProductActive)
	s.catalog.variant(t, deleted.ID, "M", "Red", "D-1", 5)
	require.NoError(t, s.catalog.products.SoftDelete(ctx, deleted.ID))
	onlyGone := s.product(t, "All variants deleted", domain.ProductActive)
	gone := s.catalog.variant(t, onlyGone.ID, "M", "Red", "G-1", 5)
	require.NoError(t, s.catalog.variants.SoftDelete(ctx, onlyGone.ID, gone.ID))

	items, total, err := store.List(ctx, withDefaults(domain.StoreFilter{}))

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Equal(t, []string{"Floral dress"}, listNames(items))
}

func TestStoreCardShowsPriceRangeStockThumbnailAndRating(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	u := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive) // base price 1,000,000
	s.catalog.variant(t, p.ID, "M", "Red", "V-M", 0)
	s.variantWithPrice(t, p.ID, "L", "Red", "V-L", 4, ptrPrice(1500000))
	require.NoError(t, s.catalog.images.Add(ctx, &domain.ProductImage{ProductID: p.ID, FilePath: "products/p/1.jpg"}))
	require.NoError(t, s.reviews.Create(ctx, &domain.Review{UserID: u.ID, ProductID: p.ID, Rating: 5, Comment: "x"}))

	items, _, err := store.List(ctx, withDefaults(domain.StoreFilter{}))

	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, int64(1000000), items[0].MinPrice)
	assert.Equal(t, int64(1500000), items[0].MaxPrice)
	assert.True(t, items[0].InStock)
	assert.Equal(t, "products/p/1.jpg", items[0].Thumbnail)
	assert.InDelta(t, 5.0, items[0].Rating, 0.0001)
	assert.Equal(t, 1, items[0].ReviewCount)
}

func TestStoreCardIsOutOfStockWhenEveryVariantIsSoldOut(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	p := s.product(t, "Floral dress", domain.ProductActive)
	s.catalog.variant(t, p.ID, "M", "Red", "V-M", 0)

	items, _, err := store.List(ctx, withDefaults(domain.StoreFilter{}))

	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.False(t, items[0].InStock)
	assert.Equal(t, 0, items[0].ReviewCount)
	assert.Equal(t, 0.0, items[0].Rating)
}

func TestStoreCategoryFilterIncludesSubcategories(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	maxi := s.catalog.category(t, "Maxi", "maxi", &s.category.ID)
	tops := s.catalog.category(t, "Tops", "tops", nil)
	inParent := s.product(t, "Plain dress", domain.ProductActive)
	s.catalog.variant(t, inParent.ID, "M", "Red", "A-1", 1)
	inChild := s.catalog.product(t, maxi.ID, "Maxi dress", domain.ProductActive)
	s.catalog.variant(t, inChild.ID, "M", "Red", "B-1", 1)
	other := s.catalog.product(t, tops.ID, "Silk top", domain.ProductActive)
	s.catalog.variant(t, other.ID, "M", "Red", "C-1", 1)

	parent, total, err := store.List(ctx, withDefaults(domain.StoreFilter{CategoryID: s.category.ID}))
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	assert.ElementsMatch(t, []string{"Plain dress", "Maxi dress"}, listNames(parent))

	child, total, err := store.List(ctx, withDefaults(domain.StoreFilter{CategoryID: maxi.ID}))
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Equal(t, []string{"Maxi dress"}, listNames(child))
}

func TestStoreSizeAndColorMustMatchTheSameVariant(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	p := s.product(t, "Floral dress", domain.ProductActive)
	s.catalog.variant(t, p.ID, "M", "Red", "V-MR", 3)
	s.catalog.variant(t, p.ID, "L", "Blue", "V-LB", 3)

	_, total, err := store.List(ctx, withDefaults(domain.StoreFilter{Size: "M", Color: "Red"}))
	require.NoError(t, err)
	assert.Equal(t, 1, total)

	_, total, err = store.List(ctx, withDefaults(domain.StoreFilter{Size: "m", Color: "BLUE"}))
	require.NoError(t, err)
	assert.Equal(t, 0, total, "there is an M and a Blue, but no Blue M")

	_, total, err = store.List(ctx, withDefaults(domain.StoreFilter{Size: "L", Color: "blue"}))
	require.NoError(t, err)
	assert.Equal(t, 1, total, "matching ignores upper and lower case")

	_, total, err = store.List(ctx, withDefaults(domain.StoreFilter{Size: "XXL"}))
	require.NoError(t, err)
	assert.Equal(t, 0, total)
}

func TestStorePriceFilterUsesTheRealVariantPrice(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	cheap := s.product(t, "Cheap top", domain.ProductActive) // base price 1,000,000
	s.catalog.variant(t, cheap.ID, "M", "Red", "C-1", 1)
	mixed := s.product(t, "Mixed dress", domain.ProductActive)
	s.variantWithPrice(t, mixed.ID, "M", "Red", "M-1", 1, ptrPrice(300000))
	s.variantWithPrice(t, mixed.ID, "L", "Red", "M-2", 1, ptrPrice(2500000))

	under, _, err := store.List(ctx, withDefaults(domain.StoreFilter{MaxPrice: ptrPrice(500000)}))
	require.NoError(t, err)
	assert.Equal(t, []string{"Mixed dress"}, listNames(under))

	between, _, err := store.List(ctx, withDefaults(domain.StoreFilter{MinPrice: ptrPrice(900000), MaxPrice: ptrPrice(1100000)}))
	require.NoError(t, err)
	assert.Equal(t, []string{"Cheap top"}, listNames(between))

	over, _, err := store.List(ctx, withDefaults(domain.StoreFilter{MinPrice: ptrPrice(2000000)}))
	require.NoError(t, err)
	assert.Equal(t, []string{"Mixed dress"}, listNames(over))
}

func TestStoreInStockFilter(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	soldOut := s.product(t, "Sold out dress", domain.ProductActive)
	s.catalog.variant(t, soldOut.ID, "M", "Red", "S-1", 0)
	available := s.product(t, "Available dress", domain.ProductActive)
	s.catalog.variant(t, available.ID, "M", "Red", "A-1", 2)

	items, total, err := store.List(ctx, withDefaults(domain.StoreFilter{InStock: true}))

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	assert.Equal(t, []string{"Available dress"}, listNames(items))
}

func TestStoreSearchMatchesNamesLiterally(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	for i, name := range []string{"Floral dress", "Silk top", "100% cotton shirt"} {
		p := s.product(t, name, domain.ProductActive)
		s.catalog.variant(t, p.ID, "M", "Red", "SKU-"+string(rune('A'+i)), 1)
	}

	found, _, err := store.List(ctx, withDefaults(domain.StoreFilter{Query: "FLORAL"}))
	require.NoError(t, err)
	assert.Equal(t, []string{"Floral dress"}, listNames(found))

	percent, _, err := store.List(ctx, withDefaults(domain.StoreFilter{Query: "%"}))
	require.NoError(t, err)
	assert.Equal(t, []string{"100% cotton shirt"}, listNames(percent), "a percent sign is not a wildcard")

	underscore, total, err := store.List(ctx, withDefaults(domain.StoreFilter{Query: "_"}))
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, underscore)
}

func TestStoreSortOrders(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	u1 := s.user(t, "one@example.com")
	u2 := s.user(t, "two@example.com")

	cheap := s.product(t, "Cheap", domain.ProductActive)
	s.variantWithPrice(t, cheap.ID, "M", "Red", "S-C", 1, ptrPrice(100000))
	mid := s.product(t, "Middle", domain.ProductActive)
	s.variantWithPrice(t, mid.ID, "M", "Red", "S-M", 1, ptrPrice(500000))
	dear := s.product(t, "Dear", domain.ProductActive)
	s.variantWithPrice(t, dear.ID, "M", "Red", "S-D", 1, ptrPrice(900000))

	require.NoError(t, s.reviews.Create(ctx, &domain.Review{UserID: u1.ID, ProductID: mid.ID, Rating: 5}))
	require.NoError(t, s.reviews.Create(ctx, &domain.Review{UserID: u2.ID, ProductID: mid.ID, Rating: 5}))
	require.NoError(t, s.reviews.Create(ctx, &domain.Review{UserID: u1.ID, ProductID: dear.ID, Rating: 3}))

	asc, _, err := store.List(ctx, withDefaults(domain.StoreFilter{Sort: domain.SortPriceAsc}))
	require.NoError(t, err)
	assert.Equal(t, []string{"Cheap", "Middle", "Dear"}, listNames(asc))

	desc, _, err := store.List(ctx, withDefaults(domain.StoreFilter{Sort: domain.SortPriceDesc}))
	require.NoError(t, err)
	assert.Equal(t, []string{"Dear", "Middle", "Cheap"}, listNames(desc))

	rated, _, err := store.List(ctx, withDefaults(domain.StoreFilter{Sort: domain.SortRating}))
	require.NoError(t, err)
	assert.Equal(t, []string{"Middle", "Dear", "Cheap"}, listNames(rated))

	newest, _, err := store.List(ctx, withDefaults(domain.StoreFilter{Sort: domain.SortNewest}))
	require.NoError(t, err)
	assert.Equal(t, []string{"Dear", "Middle", "Cheap"}, listNames(newest))
}

func TestStorePaging(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	for i := 0; i < 5; i++ {
		p := s.product(t, "Dress "+string(rune('A'+i)), domain.ProductActive)
		s.catalog.variant(t, p.ID, "M", "Red", "P-"+string(rune('A'+i)), 1)
	}

	first, total, err := store.List(ctx, withDefaults(domain.StoreFilter{PageSize: 2}))
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Len(t, first, 2)

	last, total, err := store.List(ctx, withDefaults(domain.StoreFilter{Page: 3, PageSize: 2}))
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Len(t, last, 1)

	beyond, total, err := store.List(ctx, withDefaults(domain.StoreFilter{Page: 9, PageSize: 2}))
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Empty(t, beyond)
}

func TestStoreIsActive(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	active := s.product(t, "Floral dress", domain.ProductActive)
	hidden := s.product(t, "Hidden dress", domain.ProductHidden)
	deleted := s.product(t, "Deleted dress", domain.ProductActive)
	require.NoError(t, s.catalog.products.SoftDelete(ctx, deleted.ID))

	for id, want := range map[string]bool{active.ID: true, hidden.ID: false, deleted.ID: false, ghostID: false} {
		got, err := store.IsActive(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, want, got, id)
	}
}

func TestStoreFacets(t *testing.T) {
	ctx := context.Background()
	s, store := newStore(t)
	maxi := s.catalog.category(t, "Maxi", "maxi", &s.category.ID)
	tops := s.catalog.category(t, "Tops", "tops", nil)

	dress := s.product(t, "Floral dress", domain.ProductActive) // base price 1,000,000
	s.catalog.variant(t, dress.ID, "XL", "Red", "F-XL", 1)
	s.catalog.variant(t, dress.ID, "S", "Blue", "F-S", 1)
	s.variantWithPrice(t, dress.ID, "M", "Red", "F-M", 1, ptrPrice(1800000))
	s.variantWithPrice(t, dress.ID, "Free", "Red", "F-FREE", 1, ptrPrice(900000))
	maxiDress := s.catalog.product(t, maxi.ID, "Maxi dress", domain.ProductActive)
	s.variantWithPrice(t, maxiDress.ID, "L", "Green", "X-L", 1, ptrPrice(2500000))
	top := s.catalog.product(t, tops.ID, "Silk top", domain.ProductActive)
	s.variantWithPrice(t, top.ID, "XS", "Black", "T-XS", 1, ptrPrice(400000))

	hidden := s.product(t, "Hidden dress", domain.ProductHidden)
	s.catalog.variant(t, hidden.ID, "3XL", "Pink", "H-3XL", 1)
	deleted := s.catalog.variant(t, dress.ID, "XXL", "Gold", "F-XXL", 1)
	require.NoError(t, s.catalog.variants.SoftDelete(ctx, dress.ID, deleted.ID))

	all, err := store.Facets(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, []string{"XS", "S", "M", "L", "XL", "Free"}, all.Sizes, "natural order first, unknown sizes after")
	assert.Equal(t, []string{"Black", "Blue", "Green", "Red"}, all.Colors)
	assert.Equal(t, int64(400000), all.MinPrice)
	assert.Equal(t, int64(2500000), all.MaxPrice)

	inDresses, err := store.Facets(ctx, s.category.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"S", "M", "L", "XL", "Free"}, inDresses.Sizes, "subcategory products are included")
	assert.Equal(t, int64(900000), inDresses.MinPrice)

	empty, err := store.Facets(ctx, tops.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"XS"}, empty.Sizes)
}

func TestStoreFacetsOfAnEmptyShop(t *testing.T) {
	_, store := newStore(t)

	f, err := store.Facets(context.Background(), "")

	require.NoError(t, err)
	assert.NotNil(t, f.Sizes)
	assert.Empty(t, f.Sizes)
	assert.Empty(t, f.Colors)
	assert.Equal(t, int64(0), f.MinPrice)
	assert.Equal(t, int64(0), f.MaxPrice)
}
