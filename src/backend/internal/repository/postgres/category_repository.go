package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

var _ repository.CategoryRepository = (*CategoryRepository)(nil)

type CategoryRepository struct {
	pool *pgxpool.Pool
}

func NewCategoryRepository(pool *pgxpool.Pool) *CategoryRepository {
	return &CategoryRepository{pool: pool}
}

const categoryColumns = "id::text, name, slug, parent_id::text, created_at"

func scanCategory(row pgx.Row) (*domain.Category, error) {
	var c domain.Category
	if err := row.Scan(&c.ID, &c.Name, &c.Slug, &c.ParentID, &c.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

func mapCategoryError(err error) error {
	if name, ok := uniqueViolation(err); ok && name == "categories_slug_unique" {
		return domain.ErrSlugTaken
	}
	return err
}

func (r *CategoryRepository) Create(ctx context.Context, c *domain.Category) error {
	err := r.pool.QueryRow(ctx,
		"INSERT INTO categories (name, slug, parent_id) VALUES ($1, $2, $3::uuid) RETURNING id::text, created_at",
		c.Name, c.Slug, c.ParentID,
	).Scan(&c.ID, &c.CreatedAt)
	return mapCategoryError(err)
}

func (r *CategoryRepository) FindByID(ctx context.Context, id string) (*domain.Category, error) {
	return scanCategory(r.pool.QueryRow(ctx,
		"SELECT "+categoryColumns+" FROM categories WHERE id = $1::uuid AND deleted_at IS NULL", id))
}

func (r *CategoryRepository) List(ctx context.Context) ([]domain.Category, error) {
	rows, err := r.pool.Query(ctx,
		"SELECT "+categoryColumns+" FROM categories WHERE deleted_at IS NULL ORDER BY name, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Category
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (r *CategoryRepository) Update(ctx context.Context, c *domain.Category) error {
	tag, err := r.pool.Exec(ctx,
		"UPDATE categories SET name = $2, slug = $3, parent_id = $4::uuid, updated_at = now() WHERE id = $1::uuid AND deleted_at IS NULL",
		c.ID, c.Name, c.Slug, c.ParentID)
	if err != nil {
		return mapCategoryError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CategoryRepository) SoftDelete(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx,
		"UPDATE categories SET deleted_at = now() WHERE id = $1::uuid AND deleted_at IS NULL", id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CategoryRepository) HasChildren(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM categories WHERE parent_id = $1::uuid AND deleted_at IS NULL)", id).Scan(&exists)
	return exists, err
}

func (r *CategoryRepository) HasProducts(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM products WHERE category_id = $1::uuid AND deleted_at IS NULL)", id).Scan(&exists)
	return exists, err
}
