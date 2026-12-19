package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const (
	queryStoreJoinVariants = "JOIN LATERAL (" +
		"SELECT MIN(COALESCE(v.price, p.base_price)) AS min_price, MAX(COALESCE(v.price, p.base_price)) AS max_price, " +
		"COALESCE(bool_or(v.stock > 0), false) AS in_stock " +
		"FROM product_variants v WHERE v.product_id = p.id AND v.deleted_at IS NULL" +
		") pr ON pr.min_price IS NOT NULL"

	queryStoreSelect = "SELECT p.id::text, p.category_id::text, p.name, pr.min_price, pr.max_price, pr.in_stock, " +
		"COALESCE(img.file_path, ''), COALESCE(rv.avg_rating, 0), COALESCE(rv.review_count, 0), p.created_at " +
		"FROM products p " + queryStoreJoinVariants + " " +
		"LEFT JOIN LATERAL (SELECT i.file_path FROM product_images i WHERE i.product_id = p.id " +
		"ORDER BY i.sort_order, i.created_at LIMIT 1) img ON true " +
		"LEFT JOIN LATERAL (SELECT round(avg(r.rating)::numeric, 1)::float8 AS avg_rating, count(*)::int AS review_count " +
		"FROM reviews r WHERE r.product_id = p.id) rv ON true"

	queryStoreCount = "SELECT count(*) FROM products p " + queryStoreJoinVariants

	queryStoreIsActive = "SELECT EXISTS (SELECT 1 FROM products WHERE id = $1::uuid AND deleted_at IS NULL AND status = 'active')"

	// $1 is the category (or NULL for the whole shop); its subcategories are included.
	queryStoreScope = "WHERE v.deleted_at IS NULL AND p.deleted_at IS NULL AND p.status = 'active' " +
		"AND ($1::uuid IS NULL OR p.category_id IN (SELECT c.id FROM categories c " +
		"WHERE c.deleted_at IS NULL AND (c.id = $1::uuid OR c.parent_id = $1::uuid)))"

	// Known sizes come first in their natural order, anything else follows alphabetically.
	queryStoreSizes = "SELECT v.size FROM product_variants v JOIN products p ON p.id = v.product_id " + queryStoreScope +
		" GROUP BY v.size ORDER BY array_position(ARRAY['XXS','XS','S','M','L','XL','XXL','3XL'], upper(v.size)), v.size"

	queryStoreColors = "SELECT v.color FROM product_variants v JOIN products p ON p.id = v.product_id " + queryStoreScope +
		" GROUP BY v.color ORDER BY v.color"

	queryStorePrices = "SELECT COALESCE(MIN(COALESCE(v.price, p.base_price)), 0), COALESCE(MAX(COALESCE(v.price, p.base_price)), 0) " +
		"FROM product_variants v JOIN products p ON p.id = v.product_id " + queryStoreScope
)

// storeOrder holds the only ORDER BY texts that can ever be used, so a sort value
// from a request can never become part of the SQL.
var storeOrder = map[domain.StoreSort]string{
	domain.SortNewest:    "p.created_at DESC, p.id",
	domain.SortPriceAsc:  "pr.min_price ASC, p.created_at DESC, p.id",
	domain.SortPriceDesc: "pr.min_price DESC, p.created_at DESC, p.id",
	domain.SortRating:    "COALESCE(rv.avg_rating, 0) DESC, COALESCE(rv.review_count, 0) DESC, p.created_at DESC, p.id",
}

var _ repository.StoreRepository = (*StoreRepository)(nil)

// StoreRepository is the PostgreSQL implementation of repository.StoreRepository.
type StoreRepository struct {
	pool *pgxpool.Pool
}

func NewStoreRepository(pool *pgxpool.Pool) *StoreRepository {
	return &StoreRepository{pool: pool}
}

// storeWhere builds the filter conditions. All values are passed as parameters.
func storeWhere(f domain.StoreFilter) (string, []any) {
	where := []string{"p.deleted_at IS NULL", "p.status = 'active'"}
	var args []any
	next := func(v any) int {
		args = append(args, v)
		return len(args)
	}

	if f.CategoryID != "" {
		n := next(f.CategoryID)
		where = append(where, fmt.Sprintf(
			"p.category_id IN (SELECT c.id FROM categories c WHERE c.deleted_at IS NULL AND (c.id = $%d::uuid OR c.parent_id = $%d::uuid))", n, n))
	}
	if f.Query != "" {
		where = append(where, fmt.Sprintf("p.name ILIKE '%%' || $%d || '%%'", next(escapeLike(f.Query))))
	}

	// Size, color, price and stock must all be true for one and the same variant.
	var variant []string
	if f.Size != "" {
		variant = append(variant, fmt.Sprintf("lower(v.size) = lower($%d)", next(f.Size)))
	}
	if f.Color != "" {
		variant = append(variant, fmt.Sprintf("lower(v.color) = lower($%d)", next(f.Color)))
	}
	if f.MinPrice != nil {
		variant = append(variant, fmt.Sprintf("COALESCE(v.price, p.base_price) >= $%d", next(*f.MinPrice)))
	}
	if f.MaxPrice != nil {
		variant = append(variant, fmt.Sprintf("COALESCE(v.price, p.base_price) <= $%d", next(*f.MaxPrice)))
	}
	if f.InStock {
		variant = append(variant, "v.stock > 0")
	}
	if len(variant) > 0 {
		where = append(where, "EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = p.id AND v.deleted_at IS NULL AND "+
			strings.Join(variant, " AND ")+")")
	}
	return " WHERE " + strings.Join(where, " AND "), args
}

func (r *StoreRepository) List(ctx context.Context, f domain.StoreFilter) ([]domain.StoreProduct, int, error) {
	clause, args := storeWhere(f)

	var total int
	if err := r.pool.QueryRow(ctx, queryStoreCount+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	order, ok := storeOrder[f.Sort]
	if !ok {
		order = storeOrder[domain.SortNewest]
	}
	args = append(args, f.PageSize, f.Offset())
	query := queryStoreSelect + clause +
		" ORDER BY " + order + fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []domain.StoreProduct{}
	for rows.Next() {
		var p domain.StoreProduct
		if err := rows.Scan(&p.ID, &p.CategoryID, &p.Name, &p.MinPrice, &p.MaxPrice, &p.InStock,
			&p.Thumbnail, &p.Rating, &p.ReviewCount, &p.CreatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, p)
	}
	return items, total, rows.Err()
}

func (r *StoreRepository) IsActive(ctx context.Context, productID string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, queryStoreIsActive, productID).Scan(&ok)
	return ok, err
}

// Facets runs its three independent queries at the same time.
func (r *StoreRepository) Facets(ctx context.Context, categoryID string) (domain.StoreFacets, error) {
	var scope *string
	if categoryID != "" {
		scope = &categoryID
	}

	var res domain.StoreFacets
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		res.Sizes, err = r.stringList(gctx, queryStoreSizes, scope)
		return err
	})
	g.Go(func() error {
		var err error
		res.Colors, err = r.stringList(gctx, queryStoreColors, scope)
		return err
	})
	g.Go(func() error {
		return r.pool.QueryRow(gctx, queryStorePrices, scope).Scan(&res.MinPrice, &res.MaxPrice)
	})
	if err := g.Wait(); err != nil {
		return domain.StoreFacets{}, err
	}
	return res, nil
}

func (r *StoreRepository) stringList(ctx context.Context, query string, scope *string) ([]string, error) {
	rows, err := r.pool.Query(ctx, query, scope)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
