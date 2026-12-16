package repository

import (
	"context"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// CategoryRepository stores categories. Deleting is soft. Missing rows give domain.ErrNotFound.
type CategoryRepository interface {
	Create(ctx context.Context, c *domain.Category) error // domain.ErrSlugTaken on duplicate slug
	FindByID(ctx context.Context, id string) (*domain.Category, error)
	List(ctx context.Context) ([]domain.Category, error)
	Update(ctx context.Context, c *domain.Category) error
	SoftDelete(ctx context.Context, id string) error
	HasChildren(ctx context.Context, id string) (bool, error)
	HasProducts(ctx context.Context, id string) (bool, error)
}

// ProductRepository stores products. Deleting is soft.
type ProductRepository interface {
	Create(ctx context.Context, p *domain.Product) error
	Exists(ctx context.Context, id string) (bool, error)
	// FindByID returns the product with its variants and images.
	FindByID(ctx context.Context, id string) (*domain.Product, error)
	// List returns one page of summaries and the total number of matches.
	List(ctx context.Context, f domain.ProductFilter) ([]domain.ProductSummary, int, error)
	Update(ctx context.Context, p *domain.Product) error
	SoftDelete(ctx context.Context, id string) error
}

type VariantRepository interface {
	// Create returns domain.ErrVariantExists or domain.ErrSKUTaken on duplicates.
	Create(ctx context.Context, v *domain.Variant) error
	Update(ctx context.Context, v *domain.Variant) error
	SoftDelete(ctx context.Context, productID, variantID string) error
}

type ImageRepository interface {
	Add(ctx context.Context, img *domain.ProductImage) error
	Find(ctx context.Context, productID, imageID string) (*domain.ProductImage, error)
	Delete(ctx context.Context, productID, imageID string) error
}
