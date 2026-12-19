package unit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

// ---------- fakes ----------

type fakeStore struct {
	gotFilter domain.StoreFilter
	active    map[string]bool
	facets    domain.StoreFacets
}

func (f *fakeStore) List(_ context.Context, filter domain.StoreFilter) ([]domain.StoreProduct, int, error) {
	f.gotFilter = filter
	return []domain.StoreProduct{{ID: "p1", Name: "Floral dress"}}, 41, nil
}
func (f *fakeStore) IsActive(_ context.Context, id string) (bool, error) { return f.active[id], nil }
func (f *fakeStore) Facets(context.Context, string) (domain.StoreFacets, error) {
	return f.facets, nil
}

type storeProducts struct {
	byID map[string]*domain.Product
}

func (s *storeProducts) Create(context.Context, *domain.Product) error { return nil }
func (s *storeProducts) Exists(_ context.Context, id string) (bool, error) {
	_, ok := s.byID[id]
	return ok, nil
}
func (s *storeProducts) FindByID(_ context.Context, id string) (*domain.Product, error) {
	p, ok := s.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return p, nil
}
func (s *storeProducts) List(context.Context, domain.ProductFilter) ([]domain.ProductSummary, int, error) {
	return nil, 0, nil
}
func (s *storeProducts) Update(context.Context, *domain.Product) error { return nil }
func (s *storeProducts) SoftDelete(context.Context, string) error       { return nil }

type storeReviews struct {
	summary    domain.ReviewSummary
	summaryErr error
	gotPage    int
	gotSize    int
}

func (s *storeReviews) Create(context.Context, *domain.Review) error { return nil }
func (s *storeReviews) Update(context.Context, string, string, int, string) error {
	return nil
}
func (s *storeReviews) Delete(context.Context, string) error { return nil }
func (s *storeReviews) ListByProduct(_ context.Context, _ string, page, size int) (*domain.ReviewPage, error) {
	s.gotPage, s.gotSize = page, size
	return &domain.ReviewPage{Items: []domain.Review{{ID: "r1"}}, Page: page, PageSize: size, Total: 1}, nil
}
func (s *storeReviews) Summary(context.Context, string) (domain.ReviewSummary, error) {
	return s.summary, s.summaryErr
}
func (s *storeReviews) HasDeliveredPurchase(context.Context, string, string) (bool, error) {
	return false, nil
}

type storeEnv struct {
	store    *fakeStore
	products *storeProducts
	reviews  *storeReviews
	svc      *usecase.StoreService
}

func newStoreEnv() *storeEnv {
	e := &storeEnv{
		store:    &fakeStore{active: map[string]bool{"p1": true}},
		products: &storeProducts{byID: map[string]*domain.Product{}},
		reviews:  &storeReviews{summary: domain.ReviewSummary{Count: 2, Average: 4.5}},
	}
	e.svc = usecase.NewStoreService(e.store, e.products, e.reviews)
	return e
}

func int64Ptr(n int64) *int64 { return &n }

// ---------- list ----------

func TestStoreListUsesSafeDefaults(t *testing.T) {
	e := newStoreEnv()

	page, err := e.svc.List(context.Background(), domain.StoreFilter{Query: "  dress ", Sort: "nonsense"})

	require.NoError(t, err)
	assert.Equal(t, 1, e.store.gotFilter.Page)
	assert.Equal(t, 20, e.store.gotFilter.PageSize)
	assert.Equal(t, "dress", e.store.gotFilter.Query)
	assert.Equal(t, domain.SortNewest, e.store.gotFilter.Sort)
	assert.Equal(t, 41, page.Total)
	assert.Equal(t, 20, page.PageSize)
}

func TestStoreListCapsThePageSize(t *testing.T) {
	e := newStoreEnv()

	page, err := e.svc.List(context.Background(), domain.StoreFilter{Page: 3, PageSize: 500})

	require.NoError(t, err)
	assert.Equal(t, 3, page.Page)
	assert.Equal(t, 60, page.PageSize)
	assert.Equal(t, 120, e.store.gotFilter.Offset())
}

func TestStoreListKeepsAValidSort(t *testing.T) {
	e := newStoreEnv()

	_, err := e.svc.List(context.Background(), domain.StoreFilter{Sort: domain.SortPriceDesc})

	require.NoError(t, err)
	assert.Equal(t, domain.SortPriceDesc, e.store.gotFilter.Sort)
}

func TestStoreListRejectsReversedPriceRange(t *testing.T) {
	e := newStoreEnv()

	_, err := e.svc.List(context.Background(), domain.StoreFilter{MinPrice: int64Ptr(900000), MaxPrice: int64Ptr(100000)})

	require.ErrorIs(t, err, domain.ErrInvalidPriceRange)
}

func TestStoreListAcceptsEqualOrOpenPriceRange(t *testing.T) {
	e := newStoreEnv()

	_, err := e.svc.List(context.Background(), domain.StoreFilter{MinPrice: int64Ptr(500000), MaxPrice: int64Ptr(500000)})
	require.NoError(t, err)
	_, err = e.svc.List(context.Background(), domain.StoreFilter{MinPrice: int64Ptr(500000)})
	require.NoError(t, err)
}

// ---------- detail ----------

func TestDetailReturnsActiveProductWithRating(t *testing.T) {
	e := newStoreEnv()
	e.products.byID["p1"] = &domain.Product{ID: "p1", Name: "Floral dress", Status: domain.ProductActive}

	d, err := e.svc.Detail(context.Background(), "p1")

	require.NoError(t, err)
	assert.Equal(t, "Floral dress", d.Product.Name)
	assert.Equal(t, 2, d.Reviews.Count)
	assert.InDelta(t, 4.5, d.Reviews.Average, 0.0001)
}

func TestDetailHidesInactiveProducts(t *testing.T) {
	e := newStoreEnv()
	e.products.byID["p2"] = &domain.Product{ID: "p2", Status: domain.ProductHidden}

	_, err := e.svc.Detail(context.Background(), "p2")

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestDetailOfMissingProductIsNotFound(t *testing.T) {
	e := newStoreEnv()

	_, err := e.svc.Detail(context.Background(), "ghost")

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestDetailFailsWhenTheRatingCannotBeRead(t *testing.T) {
	e := newStoreEnv()
	e.products.byID["p1"] = &domain.Product{ID: "p1", Status: domain.ProductActive}
	e.reviews.summaryErr = errors.New("database is down")

	_, err := e.svc.Detail(context.Background(), "p1")

	require.Error(t, err)
}

// ---------- reviews ----------

func TestReviewsOfInactiveProductAreNotFound(t *testing.T) {
	e := newStoreEnv()

	_, _, err := e.svc.Reviews(context.Background(), "p2", 1, 10)

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestReviewsUseSafePaging(t *testing.T) {
	e := newStoreEnv()

	page, summary, err := e.svc.Reviews(context.Background(), "p1", 0, 999)

	require.NoError(t, err)
	assert.Equal(t, 1, e.reviews.gotPage)
	assert.Equal(t, 50, e.reviews.gotSize)
	assert.Equal(t, 1, page.Total)
	assert.Equal(t, 2, summary.Count)
}

func TestFacetsArePassedThrough(t *testing.T) {
	e := newStoreEnv()
	e.store.facets = domain.StoreFacets{Sizes: []string{"S", "M"}, Colors: []string{"Red"}, MinPrice: 1, MaxPrice: 9}

	f, err := e.svc.Facets(context.Background(), "")

	require.NoError(t, err)
	assert.Equal(t, []string{"S", "M"}, f.Sizes)
	assert.Equal(t, int64(9), f.MaxPrice)
}

// ---------- response mapping ----------

func TestDisplayNameShortensTheLastName(t *testing.T) {
	assert.Equal(t, "Sara A.", dto.DisplayName("Sara Ahmadi"))
	assert.Equal(t, "Sara A.", dto.DisplayName("  Sara   Mohammadi  Ahmadi "))
	assert.Equal(t, "Sara", dto.DisplayName("Sara"))
	assert.Equal(t, "سارا ا.", dto.DisplayName("سارا احمدی"))
	assert.Equal(t, "", dto.DisplayName("   "))
}

func TestStoreProductDetailUsesRealVariantPrices(t *testing.T) {
	special := int64(1500000)
	d := &domain.ProductDetail{
		Product: &domain.Product{
			ID: "p1", BasePrice: 1000000, Status: domain.ProductActive,
			Variants: []domain.Variant{
				{ID: "v1", Size: "M", Color: "Red", Stock: 0},
				{ID: "v2", Size: "L", Color: "Red", Price: &special, Stock: 3},
			},
			Images: []domain.ProductImage{{ID: "i1", FilePath: "products/p1/a.jpg"}},
		},
		Reviews: domain.ReviewSummary{Count: 1, Average: 5},
	}

	got := dto.ToStoreProductDetail(d)

	assert.Equal(t, int64(1000000), got.MinPrice)
	assert.Equal(t, int64(1500000), got.MaxPrice)
	assert.True(t, got.InStock)
	require.Len(t, got.Variants, 2)
	assert.Equal(t, int64(1000000), got.Variants[0].Price, "no own price: the base price")
	assert.False(t, got.Variants[0].InStock)
	assert.Equal(t, int64(1500000), got.Variants[1].Price)
	assert.Equal(t, "/uploads/products/p1/a.jpg", got.Images[0].URL)
	assert.Equal(t, 1, got.Rating.Count)
}

func TestStoreProductDetailWithoutVariantsFallsBackToBasePrice(t *testing.T) {
	d := &domain.ProductDetail{Product: &domain.Product{BasePrice: 700000}}

	got := dto.ToStoreProductDetail(d)

	assert.Equal(t, int64(700000), got.MinPrice)
	assert.Equal(t, int64(700000), got.MaxPrice)
	assert.False(t, got.InStock)
	assert.NotNil(t, got.Variants)
	assert.NotNil(t, got.Images)
}

func TestReviewListShortensNamesAndKeepsSummary(t *testing.T) {
	page := &domain.ReviewPage{
		Items: []domain.Review{{ID: "r1", UserName: "Sara Ahmadi", Rating: 5, Comment: "Lovely", CreatedAt: time.Now()}},
		Page:  1, PageSize: 10, Total: 1,
	}

	got := dto.ToReviewList(page, domain.ReviewSummary{Count: 1, Average: 5})

	assert.Equal(t, "Sara A.", got.Items[0].UserName)
	assert.Equal(t, 1, got.Summary.Count)
	assert.Equal(t, 1, got.Total)
}

func TestFacetsResponseNeverHasNullLists(t *testing.T) {
	got := dto.ToFacetsResponse(domain.StoreFacets{})

	assert.NotNil(t, got.Sizes)
	assert.NotNil(t, got.Colors)
}
