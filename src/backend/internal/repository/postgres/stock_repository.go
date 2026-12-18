package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const (
	queryStockLock = "SELECT v.id::text, v.product_id::text, p.name, v.size, v.color, v.sku, " +
		"COALESCE(v.price, p.base_price), v.stock, " +
		"(v.deleted_at IS NULL AND p.deleted_at IS NULL AND p.status = 'active') " +
		"FROM product_variants v JOIN products p ON p.id = v.product_id " +
		"WHERE v.id = ANY($1::text[]::uuid[]) ORDER BY v.id FOR UPDATE OF v"

	// The condition stock >= $2 makes the update refuse to go below zero, even without a prior check.
	queryStockDecrease = "UPDATE product_variants SET stock = stock - $2, updated_at = now() " +
		"WHERE id = $1::uuid AND stock >= $2"

	queryStockIncrease = "UPDATE product_variants SET stock = stock + $2, updated_at = now() WHERE id = $1::uuid"
)

var _ repository.StockRepository = (*StockRepository)(nil)

type StockRepository struct {
	pool *pgxpool.Pool
}

func NewStockRepository(pool *pgxpool.Pool) *StockRepository {
	return &StockRepository{pool: pool}
}

func (r *StockRepository) LockVariants(ctx context.Context, variantIDs []string) ([]domain.OrderableVariant, error) {
	out := []domain.OrderableVariant{}
	if len(variantIDs) == 0 {
		return out, nil
	}

	rows, err := conn(ctx, r.pool).Query(ctx, queryStockLock, variantIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var v domain.OrderableVariant
		if err := rows.Scan(&v.VariantID, &v.ProductID, &v.ProductName, &v.Size, &v.Color,
			&v.SKU, &v.UnitPrice, &v.Stock, &v.Available); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *StockRepository) Decrease(ctx context.Context, variantID string, quantity int) error {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryStockDecrease, variantID, quantity)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrOutOfStock
	}
	return nil
}

func (r *StockRepository) Increase(ctx context.Context, variantID string, quantity int) error {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryStockIncrease, variantID, quantity)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
