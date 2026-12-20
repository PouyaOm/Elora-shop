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
	// DescribeLines looks up the product data of variants that are not in a database cart,
	// for example the lines of a guest cart. Unknown variants are left out.
	DescribeLines(ctx context.Context, lines []domain.CartLine) ([]domain.CartItem, error)
}

// GuestCartRepository keeps the carts of visitors who are not logged in, under a secret token.
// Carts expire after a while without changes. The implementation lives in internal/cache (Redis).
type GuestCartRepository interface {
	Get(ctx context.Context, token string) ([]domain.CartLine, error)
	// Add adds to the quantity of a variant (at most 100). It returns domain.ErrCartFull
	// when the cart already holds the maximum number of different variants.
	Add(ctx context.Context, token, variantID string, quantity int) error
	// Set replaces the quantity of a variant that is in the cart, or returns domain.ErrNotFound.
	Set(ctx context.Context, token, variantID string, quantity int) error
	Remove(ctx context.Context, token, variantID string) error // domain.ErrNotFound if not in the cart
	Clear(ctx context.Context, token string) error
}
