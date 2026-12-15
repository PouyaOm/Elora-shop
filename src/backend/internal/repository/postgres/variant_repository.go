package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

var _ repository.VariantRepository = (*VariantRepository)(nil)

type VariantRepository struct {
	pool *pgxpool.Pool
}

func NewVariantRepository(pool *pgxpool.Pool) *VariantRepository {
	return &VariantRepository{pool: pool}
}

func mapVariantError(err error) error {
	if name, ok := uniqueViolation(err); ok {
		switch name {
		case "variants_product_size_color_unique":
			return domain.ErrVariantExists
		case "variants_sku_unique":
			return domain.ErrSKUTaken
		}
	}
	if isForeignKeyViolation(err) {
		return domain.ErrNotFound
	}
	return err
}

func (r *VariantRepository) Create(ctx context.Context, v *domain.Variant) error {
	err := r.pool.QueryRow(ctx,
		"INSERT INTO product_variants (product_id, size, color, sku, price, stock) VALUES ($1::uuid, $2, $3, $4, $5, $6) RETURNING id::text",
		v.ProductID, v.Size, v.Color, v.SKU, v.Price, v.Stock,
	).Scan(&v.ID)
	return mapVariantError(err)
}

func (r *VariantRepository) Update(ctx context.Context, v *domain.Variant) error {
	tag, err := r.pool.Exec(ctx,
		"UPDATE product_variants SET size = $3, color = $4, sku = $5, price = $6, stock = $7, updated_at = now() "+
			"WHERE id = $2::uuid AND product_id = $1::uuid AND deleted_at IS NULL",
		v.ProductID, v.ID, v.Size, v.Color, v.SKU, v.Price, v.Stock)
	if err != nil {
		return mapVariantError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *VariantRepository) SoftDelete(ctx context.Context, productID, variantID string) error {
	tag, err := r.pool.Exec(ctx,
		"UPDATE product_variants SET deleted_at = now() WHERE id = $2::uuid AND product_id = $1::uuid AND deleted_at IS NULL",
		productID, variantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
