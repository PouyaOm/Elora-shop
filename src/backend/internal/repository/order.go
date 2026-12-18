package repository

import (
	"context"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// StockRepository reads and changes variant stock for orders.
// Call it inside TxManager.WithinTx so the locks last until the order is saved.
type StockRepository interface {
	// LockVariants reads the variants and locks their rows until the transaction ends.
	// Rows are locked in id order, so two orders can never wait for each other.
	LockVariants(ctx context.Context, variantIDs []string) ([]domain.OrderableVariant, error)
	// Decrease takes quantity from stock. It returns domain.ErrOutOfStock if there is not enough.
	Decrease(ctx context.Context, variantID string, quantity int) error
	// Increase puts quantity back, for example when an order is cancelled.
	Increase(ctx context.Context, variantID string, quantity int) error
}

// OrderRepository stores orders and their items.
type OrderRepository interface {
	// Create saves the order and its items together and fills the generated ids.
	Create(ctx context.Context, o *domain.Order) error
	// FindByID returns the order with its items, or domain.ErrNotFound.
	FindByID(ctx context.Context, id string) (*domain.Order, error)
	List(ctx context.Context, f domain.OrderFilter) (*domain.OrderPage, error)
	// UpdateStatus changes the status only if it is still `from`. It returns false if it was not.
	UpdateStatus(ctx context.Context, id string, from, to domain.OrderStatus) (bool, error)
}
