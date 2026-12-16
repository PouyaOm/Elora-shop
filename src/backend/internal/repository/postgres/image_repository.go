package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

var _ repository.ImageRepository = (*ImageRepository)(nil)

type ImageRepository struct {
	pool *pgxpool.Pool
}

func NewImageRepository(pool *pgxpool.Pool) *ImageRepository {
	return &ImageRepository{pool: pool}
}

// Add stores the record and puts the image last in the product's order.
func (r *ImageRepository) Add(ctx context.Context, img *domain.ProductImage) error {
	err := r.pool.QueryRow(ctx,
		"INSERT INTO product_images (product_id, file_path, sort_order) VALUES ($1::uuid, $2, "+
			"COALESCE((SELECT MAX(sort_order) + 1 FROM product_images WHERE product_id = $1::uuid), 0)) "+
			"RETURNING id::text, sort_order",
		img.ProductID, img.FilePath,
	).Scan(&img.ID, &img.SortOrder)
	if err != nil && isForeignKeyViolation(err) {
		return domain.ErrNotFound
	}
	return err
}

func (r *ImageRepository) Find(ctx context.Context, productID, imageID string) (*domain.ProductImage, error) {
	var img domain.ProductImage
	err := r.pool.QueryRow(ctx,
		"SELECT id::text, product_id::text, file_path, sort_order FROM product_images WHERE id = $2::uuid AND product_id = $1::uuid",
		productID, imageID,
	).Scan(&img.ID, &img.ProductID, &img.FilePath, &img.SortOrder)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &img, nil
}

func (r *ImageRepository) Delete(ctx context.Context, productID, imageID string) error {
	tag, err := r.pool.Exec(ctx,
		"DELETE FROM product_images WHERE id = $2::uuid AND product_id = $1::uuid", productID, imageID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
