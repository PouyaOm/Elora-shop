package usecase

import (
	"context"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const (
	defaultStorePageSize = 20
	maxStorePageSize     = 60
)

// StoreService contains the public storefront rules.
type StoreService struct {
	store    repository.StoreRepository
	products repository.ProductRepository
	reviews  repository.ReviewRepository
}

func NewStoreService(
	store repository.StoreRepository,
	products repository.ProductRepository,
	reviews repository.ReviewRepository,
) *StoreService {
	return &StoreService{store: store, products: products, reviews: reviews}
}

// normalizePaging replaces missing or out-of-range values with safe ones.
func normalizePaging(page, size, def, max int) (int, int) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = def
	}
	if size > max {
		size = max
	}
	return page, size
}

func (s *StoreService) List(ctx context.Context, f domain.StoreFilter) (*domain.StorePage, error) {
	f.Page, f.PageSize = normalizePaging(f.Page, f.PageSize, defaultStorePageSize, maxStorePageSize)
	f.Query = strings.TrimSpace(f.Query)
	f.Size = strings.TrimSpace(f.Size)
	f.Color = strings.TrimSpace(f.Color)
	if !f.Sort.Valid() {
		f.Sort = domain.SortNewest
	}
	if f.MinPrice != nil && f.MaxPrice != nil && *f.MinPrice > *f.MaxPrice {
		return nil, domain.ErrInvalidPriceRange
	}

	items, total, err := s.store.List(ctx, f)
	if err != nil {
		return nil, err
	}
	return &domain.StorePage{Items: items, Page: f.Page, PageSize: f.PageSize, Total: total}, nil
}

// Detail returns a product that is on sale. The product and its rating are independent
// reads, so they run at the same time. A hidden product is reported as not found.
func (s *StoreService) Detail(ctx context.Context, id string) (*domain.ProductDetail, error) {
	var (
		product *domain.Product
		summary domain.ReviewSummary
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		product, err = s.products.FindByID(gctx, id)
		return err
	})
	g.Go(func() error {
		var err error
		summary, err = s.reviews.Summary(gctx, id)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	if product.Status != domain.ProductActive {
		return nil, domain.ErrNotFound
	}
	return &domain.ProductDetail{Product: product, Reviews: summary}, nil
}

// Reviews returns one page of the reviews of a product that is on sale, with its summary.
func (s *StoreService) Reviews(ctx context.Context, productID string, page, pageSize int) (*domain.ReviewPage, domain.ReviewSummary, error) {
	active, err := s.store.IsActive(ctx, productID)
	if err != nil {
		return nil, domain.ReviewSummary{}, err
	}
	if !active {
		return nil, domain.ReviewSummary{}, domain.ErrNotFound
	}
	page, pageSize = normalizePaging(page, pageSize, 10, 50)

	var (
		list    *domain.ReviewPage
		summary domain.ReviewSummary
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		list, err = s.reviews.ListByProduct(gctx, productID, page, pageSize)
		return err
	})
	g.Go(func() error {
		var err error
		summary, err = s.reviews.Summary(gctx, productID)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, domain.ReviewSummary{}, err
	}
	return list, summary, nil
}

func (s *StoreService) Facets(ctx context.Context, categoryID string) (domain.StoreFacets, error) {
	return s.store.Facets(ctx, categoryID)
}
