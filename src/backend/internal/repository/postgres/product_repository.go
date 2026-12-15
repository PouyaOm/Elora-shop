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

var _ repository.ProductRepository = (*ProductRepository)(nil)

type ProductRepository struct {
	pool *pgxpool.Pool
}

func NewProductRepository(pool *pgxpool.Pool) *ProductRepository {
	return &ProductRepository{pool: pool}
}

const productColumns = "id::text, category_id::text, name, description, base_price, status, created_at"

const summarySelect = "SELECT p.id::text, p.category_id::text, p.name, p.base_price, p.status, p.created_at, " +
	"COALESCE((SELECT SUM(v.stock) FROM product_variants v WHERE v.product_id = p.id AND v.deleted_at IS NULL), 0)::int, " +
	"COALESCE((SELECT i.file_path FROM product_images i WHERE i.product_id = p.id ORDER BY i.sort_order, i.created_at LIMIT 1), '') " +
	"FROM products p"

func scanProduct(row pgx.Row) (*domain.Product, error) {
	var p domain.Product
	var status string
	if err := row.Scan(&p.ID, &p.CategoryID, &p.Name, &p.Description, &p.BasePrice, &status, &p.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	p.Status = domain.ProductStatus(status)
	return &p, nil
}

func (r *ProductRepository) Create(ctx context.Context, p *domain.Product) error {
	err := r.pool.QueryRow(ctx,
		"INSERT INTO products (category_id, name, description, base_price, status) VALUES ($1::uuid, $2, $3, $4, $5) RETURNING id::text, created_at",
		p.CategoryID, p.Name, p.Description, p.BasePrice, string(p.Status),
	).Scan(&p.ID, &p.CreatedAt)
	if err != nil && isForeignKeyViolation(err) {
		return domain.ErrInvalidCategory
	}
	return err
}

func (r *ProductRepository) Exists(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM products WHERE id = $1::uuid AND deleted_at IS NULL)", id).Scan(&exists)
	return exists, err
}

func (r *ProductRepository) FindByID(ctx context.Context, id string) (*domain.Product, error) {
	p, err := scanProduct(r.pool.QueryRow(ctx,
		"SELECT "+productColumns+" FROM products WHERE id = $1::uuid AND deleted_at IS NULL", id))
	if err != nil {
		return nil, err
	}
	if p.Variants, err = r.listVariants(ctx, id); err != nil {
		return nil, err
	}
	if p.Images, err = r.listImages(ctx, id); err != nil {
		return nil, err
	}
	return p, nil
}

func (r *ProductRepository) listVariants(ctx context.Context, productID string) ([]domain.Variant, error) {
	rows, err := r.pool.Query(ctx,
		"SELECT id::text, product_id::text, size, color, sku, price, stock FROM product_variants "+
			"WHERE product_id = $1::uuid AND deleted_at IS NULL ORDER BY created_at, id", productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Variant{}
	for rows.Next() {
		var v domain.Variant
		if err := rows.Scan(&v.ID, &v.ProductID, &v.Size, &v.Color, &v.SKU, &v.Price, &v.Stock); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *ProductRepository) listImages(ctx context.Context, productID string) ([]domain.ProductImage, error) {
	rows, err := r.pool.Query(ctx,
		"SELECT id::text, product_id::text, file_path, sort_order FROM product_images "+
			"WHERE product_id = $1::uuid ORDER BY sort_order, created_at, id", productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.ProductImage{}
	for rows.Next() {
		var img domain.ProductImage
		if err := rows.Scan(&img.ID, &img.ProductID, &img.FilePath, &img.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (r *ProductRepository) List(ctx context.Context, f domain.ProductFilter) ([]domain.ProductSummary, int, error) {
	where := []string{"p.deleted_at IS NULL"}
	var args []any
	add := func(format string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(format, len(args)))
	}
	if f.CategoryID != "" {
		add("p.category_id = $%d::uuid", f.CategoryID)
	}
	if f.Status != "" {
		add("p.status = $%d", f.Status)
	}
	if f.Query != "" {
		add("p.name ILIKE '%%' || $%d || '%%'", escapeLike(f.Query))
	}
	clause := " WHERE " + strings.Join(where, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM products p"+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.PageSize, f.Offset())
	query := summarySelect + clause +
		fmt.Sprintf(" ORDER BY p.created_at DESC, p.id LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []domain.ProductSummary{}
	for rows.Next() {
		var s domain.ProductSummary
		var status string
		if err := rows.Scan(&s.ID, &s.CategoryID, &s.Name, &s.BasePrice, &status, &s.CreatedAt, &s.TotalStock, &s.Thumbnail); err != nil {
			return nil, 0, err
		}
		s.Status = domain.ProductStatus(status)
		items = append(items, s)
	}
	return items, total, rows.Err()
}

func (r *ProductRepository) Update(ctx context.Context, p *domain.Product) error {
	tag, err := r.pool.Exec(ctx,
		"UPDATE products SET category_id = $2::uuid, name = $3, description = $4, base_price = $5, status = $6, updated_at = now() "+
			"WHERE id = $1::uuid AND deleted_at IS NULL",
		p.ID, p.CategoryID, p.Name, p.Description, p.BasePrice, string(p.Status))
	if err != nil {
		if isForeignKeyViolation(err) {
			return domain.ErrInvalidCategory
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ProductRepository) SoftDelete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx,
		"UPDATE products SET deleted_at = now() WHERE id = $1::uuid AND deleted_at IS NULL", id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
