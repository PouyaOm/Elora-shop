package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const (
	// Cancelled orders are left out of every report.
	querySalesByDay = "SELECT (o.created_at AT TIME ZONE $3)::date AS day, count(*)::int, COALESCE(SUM(o.total), 0)::bigint " +
		"FROM orders o WHERE o.status <> 'cancelled' AND o.created_at >= $1 AND o.created_at < $2 " +
		"GROUP BY day ORDER BY day"

	queryTopProducts = "SELECT oi.product_id::text, MAX(oi.product_name), SUM(oi.quantity)::bigint, SUM(oi.line_total)::bigint " +
		"FROM order_items oi JOIN orders o ON o.id = oi.order_id " +
		"WHERE o.status <> 'cancelled' AND o.created_at >= $1 AND o.created_at < $2 " +
		"GROUP BY oi.product_id " +
		"ORDER BY SUM(oi.quantity) DESC, SUM(oi.line_total) DESC, oi.product_id LIMIT $3"

	queryLowStock = "SELECT v.id::text, p.id::text, p.name, v.size, v.color, v.sku, v.stock " +
		"FROM product_variants v JOIN products p ON p.id = v.product_id " +
		"WHERE v.deleted_at IS NULL AND p.deleted_at IS NULL AND p.status = 'active' AND v.stock <= $1 " +
		"ORDER BY v.stock, p.name, v.id LIMIT $2"
)

var _ repository.ReportRepository = (*ReportRepository)(nil)

// ReportRepository is the PostgreSQL implementation of repository.ReportRepository.
type ReportRepository struct {
	pool *pgxpool.Pool
}

func NewReportRepository(pool *pgxpool.Pool) *ReportRepository {
	return &ReportRepository{pool: pool}
}

func (r *ReportRepository) SalesByDay(ctx context.Context, from, to time.Time, timeZone string) ([]domain.DailySales, error) {
	rows, err := conn(ctx, r.pool).Query(ctx, querySalesByDay, from, to, timeZone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.DailySales{}
	for rows.Next() {
		var d domain.DailySales
		if err := rows.Scan(&d.Day, &d.Orders, &d.Revenue); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *ReportRepository) TopProducts(ctx context.Context, from, to time.Time, limit int) ([]domain.TopProduct, error) {
	rows, err := conn(ctx, r.pool).Query(ctx, queryTopProducts, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.TopProduct{}
	for rows.Next() {
		var t domain.TopProduct
		if err := rows.Scan(&t.ProductID, &t.Name, &t.Quantity, &t.Revenue); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *ReportRepository) LowStock(ctx context.Context, threshold, limit int) ([]domain.LowStockItem, error) {
	rows, err := conn(ctx, r.pool).Query(ctx, queryLowStock, threshold, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.LowStockItem{}
	for rows.Next() {
		var l domain.LowStockItem
		if err := rows.Scan(&l.VariantID, &l.ProductID, &l.ProductName, &l.Size, &l.Color, &l.SKU, &l.Stock); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
