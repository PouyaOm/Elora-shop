package repository

import (
	"context"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// CartRepository stores the carts of logged-in users.
type CartRepository interface {
	// GetOrCreate returns the user's cart with its items, creating an empty cart on first use.
	GetOrCreate(ctx context.Context, userID string) (*domain.Cart, error)
	// AddItem adds the quantity to the variant's line (at most 100 in total).
	// It returns domain.ErrNotFound if the variant or its product is deleted or hidden.
	AddItem(ctx context.Context, cartID, variantID string, quantity int) error
	SetQuantity(ctx context.Context, cartID, variantID string, quantity int) error
	RemoveItem(ctx context.Context, cartID, variantID string) error
	Clear(ctx context.Context, cartID string) error
	// Merge adds the guest-cart lines in one statement. Unknown or unavailable variants are skipped.
	Merge(ctx context.Context, cartID string, lines []domain.CartLine) error
}
