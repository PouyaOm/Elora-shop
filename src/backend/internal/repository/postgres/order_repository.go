package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const (
	queryOrderInsert = "INSERT INTO orders (user_id, coupon_id, coupon_code, status, subtotal, discount_amount, total, " +
		"shipping_name, shipping_phone, shipping_city, shipping_address, shipping_postal_code) " +
		"VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) " +
		"RETURNING id::text, created_at, updated_at"

	queryOrderItemInsert = "INSERT INTO order_items (order_id, product_id, variant_id, product_name, size, color, sku, " +
		"unit_price, quantity, line_total) " +
		"VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10) RETURNING id::text"

	queryOrderFind = "SELECT id::text, user_id::text, coupon_id::text, coupon_code, status, subtotal, discount_amount, total, " +
		"shipping_name, shipping_phone, shipping_city, shipping_address, shipping_postal_code, created_at, updated_at " +
		"FROM orders WHERE id = $1::uuid"

	queryOrderItems = "SELECT id::text, order_id::text, product_id::text, variant_id::text, product_name, size, color, sku, " +
		"unit_price, quantity, line_total FROM order_items WHERE order_id = $1::uuid ORDER BY product_name, size, color, id"

	queryOrderSummarySelect = "SELECT o.id::text, o.user_id::text, u.email, o.status, o.total, " +
		"COALESCE((SELECT SUM(oi.quantity) FROM order_items oi WHERE oi.order_id = o.id), 0)::int, o.created_at " +
		"FROM orders o JOIN users u ON u.id = o.user_id"

	queryOrderCount = "SELECT count(*) FROM orders o"

	queryOrderUpdateStatus = "UPDATE orders SET status = $3, updated_at = now() WHERE id = $1::uuid AND status = $2"
)

var _ repository.OrderRepository = (*OrderRepository)(nil)

type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

// Create inserts the order and its items. It joins the transaction in ctx, or opens its own,
// so an order is never saved without its items.
func (r *OrderRepository) Create(ctx context.Context, o *domain.Order) error {
	return inTx(ctx, r.pool, func(db dbtx) error {
		err := db.QueryRow(ctx, queryOrderInsert,
			o.UserID, o.CouponID, o.CouponCode, string(o.Status), o.Subtotal, o.DiscountAmount, o.Total,
			o.Shipping.Name, o.Shipping.Phone, o.Shipping.City, o.Shipping.Address, o.Shipping.PostalCode,
		).Scan(&o.ID, &o.CreatedAt, &o.UpdatedAt)
		if err != nil {
			return err
		}

		for i := range o.Items {
			it := &o.Items[i]
			it.OrderID = o.ID
			it.LineTotal = it.UnitPrice * int64(it.Quantity)
			err := db.QueryRow(ctx, queryOrderItemInsert,
				o.ID, it.ProductID, it.VariantID, it.ProductName, it.Size, it.Color, it.SKU,
				it.UnitPrice, it.Quantity, it.LineTotal,
			).Scan(&it.ID)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *OrderRepository) FindByID(ctx context.Context, id string) (*domain.Order, error) {
	db := conn(ctx, r.pool)

	var o domain.Order
	var status string
	err := db.QueryRow(ctx, queryOrderFind, id).Scan(
		&o.ID, &o.UserID, &o.CouponID, &o.CouponCode, &status, &o.Subtotal, &o.DiscountAmount, &o.Total,
		&o.Shipping.Name, &o.Shipping.Phone, &o.Shipping.City, &o.Shipping.Address, &o.Shipping.PostalCode,
		&o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	o.Status = domain.OrderStatus(status)

	rows, err := db.Query(ctx, queryOrderItems, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	o.Items = []domain.OrderItem{}
	for rows.Next() {
		var it domain.OrderItem
		if err := rows.Scan(&it.ID, &it.OrderID, &it.ProductID, &it.VariantID, &it.ProductName, &it.Size,
			&it.Color, &it.SKU, &it.UnitPrice, &it.Quantity, &it.LineTotal); err != nil {
			return nil, err
		}
		o.Items = append(o.Items, it)
	}
	return &o, rows.Err()
}

func (r *OrderRepository) List(ctx context.Context, f domain.OrderFilter) (*domain.OrderPage, error) {
	db := conn(ctx, r.pool)

	where := []string{}
	var args []any
	add := func(format string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(format, len(args)))
	}
	if f.UserID != "" {
		add("o.user_id = $%d::uuid", f.UserID)
	}
	if f.Status != "" {
		add("o.status = $%d", f.Status)
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := db.QueryRow(ctx, queryOrderCount+clause, args...).Scan(&total); err != nil {
		return nil, err
	}

	args = append(args, f.PageSize, f.Offset())
	query := queryOrderSummarySelect + clause +
		fmt.Sprintf(" ORDER BY o.created_at DESC, o.id LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	page := &domain.OrderPage{Items: []domain.OrderSummary{}, Page: f.Page, PageSize: f.PageSize, Total: total}
	for rows.Next() {
		var s domain.OrderSummary
		var status string
		if err := rows.Scan(&s.ID, &s.UserID, &s.UserEmail, &status, &s.Total, &s.ItemCount, &s.CreatedAt); err != nil {
			return nil, err
		}
		s.Status = domain.OrderStatus(status)
		page.Items = append(page.Items, s)
	}
	return page, rows.Err()
}

func (r *OrderRepository) UpdateStatus(ctx context.Context, id string, from, to domain.OrderStatus) (bool, error) {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryOrderUpdateStatus, id, string(from), string(to))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
