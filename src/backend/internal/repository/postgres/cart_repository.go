package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const (
	queryCartThumbnail = "COALESCE((SELECT i.file_path FROM product_images i WHERE i.product_id = p.id " +
		"ORDER BY i.sort_order, i.created_at LIMIT 1), '')"

	queryCartGetOrCreate = "INSERT INTO carts (user_id) VALUES ($1::uuid) " +
		"ON CONFLICT (user_id) DO UPDATE SET updated_at = now() RETURNING id::text"

	queryCartItems = "SELECT ci.id::text, ci.variant_id::text, v.product_id::text, p.name, v.size, v.color, v.sku, " +
		"COALESCE(v.price, p.base_price), v.stock, ci.quantity, " +
		"(v.deleted_at IS NULL AND p.deleted_at IS NULL AND p.status = 'active') " +
		queryCartThumbnail + " " +
		"FROM cart_items ci " +
		"JOIN product_variants v ON v.id = ci.variant_id " +
		"JOIN products p ON p.id = v.product_id " +
		"WHERE ci.cart_id = $1::uuid ORDER BY ci.created_at, ci.id"

	queryCartAddItem = "INSERT INTO cart_items (cart_id, variant_id, quantity) " +
		"SELECT $1::uuid, v.id, LEAST($3::int, 100) FROM product_variants v " +
		"JOIN products p ON p.id = v.product_id " +
		"WHERE v.id = $2::uuid AND v.deleted_at IS NULL AND p.deleted_at IS NULL AND p.status = 'active' " +
		"ON CONFLICT (cart_id, variant_id) DO UPDATE " +
		"SET quantity = LEAST(cart_items.quantity + EXCLUDED.quantity, 100), updated_at = now()"

	queryCartSetQuantity = "UPDATE cart_items SET quantity = $3, updated_at = now() " +
		"WHERE cart_id = $1::uuid AND variant_id = $2::uuid"

	queryCartRemoveItem = "DELETE FROM cart_items WHERE cart_id = $1::uuid AND variant_id = $2::uuid"

	queryCartClear = "DELETE FROM cart_items WHERE cart_id = $1::uuid"

	queryCartMerge = "INSERT INTO cart_items (cart_id, variant_id, quantity) " +
		"SELECT $1::uuid, v.id, LEAST(SUM(x.qty), 100)::int " +
		"FROM unnest($2::text[], $3::int[]) AS x(variant_id, qty) " +
		"JOIN product_variants v ON v.id = x.variant_id::uuid AND v.deleted_at IS NULL " +
		"JOIN products p ON p.id = v.product_id AND p.deleted_at IS NULL AND p.status = 'active' " +
		"WHERE x.qty > 0 GROUP BY v.id " +
		"ON CONFLICT (cart_id, variant_id) DO UPDATE " +
		"SET quantity = LEAST(cart_items.quantity + EXCLUDED.quantity, 100), updated_at = now()"

	queryCartDescribe = "SELECT v.id::text, v.product_id::text, p.name, v.size, v.color, v.sku, " +
		"COALESCE(v.price, p.base_price), v.stock, x.qty, " +
		"(v.deleted_at IS NULL AND p.deleted_at IS NULL AND p.status = 'active'), " +
		queryCartThumbnail + " " +
		"FROM unnest($1::text[], $2::int[]) AS x(variant_id, qty) " +
		"JOIN product_variants v ON v.id = x.variant_id::uuid " +
		"JOIN products p ON p.id = v.product_id " +
		"ORDER BY p.name, v.size, v.color, v.id"
)

var _ repository.CartRepository = (*CartRepository)(nil)

type CartRepository struct {
	pool *pgxpool.Pool
}

func NewCartRepository(pool *pgxpool.Pool) *CartRepository {
	return &CartRepository{pool: pool}
}

func (r *CartRepository) GetOrCreate(ctx context.Context, userID string) (*domain.Cart, error) {
	db := conn(ctx, r.pool)

	cart := &domain.Cart{UserID: userID, Items: []domain.CartItem{}}
	if err := db.QueryRow(ctx, queryCartGetOrCreate, userID).Scan(&cart.ID); err != nil {
		if isForeignKeyViolation(err) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	rows, err := db.Query(ctx, queryCartItems, cart.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var it domain.CartItem
		if err := rows.Scan(&it.ID, &it.VariantID, &it.ProductID, &it.ProductName, &it.Size, &it.Color,
			&it.SKU, &it.UnitPrice, &it.Stock, &it.Quantity, &it.Available, &it.Thumbnail); err != nil {
			return nil, err
		}
		cart.Items = append(cart.Items, it)
	}
	return cart, rows.Err()
}

func (r *CartRepository) AddItem(ctx context.Context, cartID, variantID string, quantity int) error {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryCartAddItem, cartID, variantID, quantity)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CartRepository) SetQuantity(ctx context.Context, cartID, variantID string, quantity int) error {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryCartSetQuantity, cartID, variantID, quantity)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CartRepository) RemoveItem(ctx context.Context, cartID, variantID string) error {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryCartRemoveItem, cartID, variantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CartRepository) Clear(ctx context.Context, cartID string) error {
	_, err := conn(ctx, r.pool).Exec(ctx, queryCartClear, cartID)
	return err
}

func (r *CartRepository) Merge(ctx context.Context, cartID string, lines []domain.CartLine) error {
	if len(lines) == 0 {
		return nil
	}
	variantIDs := make([]string, 0, len(lines))
	quantities := make([]int32, 0, len(lines))
	for _, l := range lines {
		variantIDs = append(variantIDs, l.VariantID)
		quantities = append(quantities, int32(l.Quantity))
	}
	_, err := conn(ctx, r.pool).Exec(ctx, queryCartMerge, cartID, variantIDs, quantities)
	return err
}

func (r *CartRepository) DescribeLines(ctx context.Context, lines []domain.CartLine) ([]domain.CartItem, error) {
	out := []domain.CartItem{}
	if len(lines) == 0 {
		return out, nil
	}
	variantIDs := make([]string, 0, len(lines))
	quantities := make([]int32, 0, len(lines))
	for _, l := range lines {
		variantIDs = append(variantIDs, l.VariantID)
		quantities = append(quantities, int32(l.Quantity))
	}

	rows, err := conn(ctx, r.pool).Query(ctx, queryCartDescribe, variantIDs, quantities)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var it domain.CartItem
		if err := rows.Scan(&it.VariantID, &it.ProductID, &it.ProductName, &it.Size, &it.Color, &it.SKU,
			&it.UnitPrice, &it.Stock, &it.Quantity, &it.Available, &it.Thumbnail); err != nil {
			return nil, err
		}
		it.ID = it.VariantID // there is no cart row for these lines
		out = append(out, it)
	}
	return out, rows.Err()
}
