package repository

import (
	"context"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// StoreRepository answers the public storefront questions. It only ever returns
// active, not deleted products that have at least one variant.
type StoreRepository interface {
	// List returns one page of products and the total number of matches.
	List(ctx context.Context, f domain.StoreFilter) ([]domain.StoreProduct, int, error)
	// IsActive tells whether the product is on sale (active and not deleted).
	IsActive(ctx context.Context, productID string) (bool, error)
	// Facets returns the sizes, colors and price range of the sellable products.
	// An empty categoryID means the whole shop.
	Facets(ctx context.Context, categoryID string) (domain.StoreFacets, error)
}
