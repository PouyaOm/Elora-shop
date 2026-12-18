package repository

import (
	"context"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// ReviewRepository stores product reviews.
type ReviewRepository interface {
	// Create returns domain.ErrAlreadyReviewed if the user already reviewed the product.
	Create(ctx context.Context, r *domain.Review) error
	Update(ctx context.Context, userID, productID string, rating int, comment string) error
	Delete(ctx context.Context, id string) error
	ListByProduct(ctx context.Context, productID string, page, pageSize int) (*domain.ReviewPage, error)
	Summary(ctx context.Context, productID string) (domain.ReviewSummary, error)
	// HasDeliveredPurchase tells whether the user received an order containing the product.
	HasDeliveredPurchase(ctx context.Context, userID, productID string) (bool, error)
}
