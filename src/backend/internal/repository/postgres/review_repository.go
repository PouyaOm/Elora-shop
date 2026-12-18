package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const (
	queryReviewCreate = "INSERT INTO reviews (user_id, product_id, rating, comment) " +
		"VALUES ($1::uuid, $2::uuid, $3, $4) RETURNING id::text, created_at"

	queryReviewUpdate = "UPDATE reviews SET rating = $3, comment = $4, updated_at = now() " +
		"WHERE user_id = $1::uuid AND product_id = $2::uuid"

	queryReviewDelete = "DELETE FROM reviews WHERE id = $1::uuid"

	queryReviewList = "SELECT r.id::text, r.user_id::text, u.full_name, r.product_id::text, r.rating, r.comment, r.created_at " +
		"FROM reviews r JOIN users u ON u.id = r.user_id " +
		"WHERE r.product_id = $1::uuid ORDER BY r.created_at DESC, r.id LIMIT $2 OFFSET $3"

	queryReviewCount = "SELECT count(*) FROM reviews WHERE product_id = $1::uuid"

	queryReviewSummary = "SELECT count(*), COALESCE(round(avg(rating)::numeric, 1), 0)::float8 " +
		"FROM reviews WHERE product_id = $1::uuid"

	queryReviewHasPurchase = "SELECT EXISTS (SELECT 1 FROM orders o JOIN order_items oi ON oi.order_id = o.id " +
		"WHERE o.user_id = $1::uuid AND oi.product_id = $2::uuid AND o.status = 'delivered')"
)

var _ repository.ReviewRepository = (*ReviewRepository)(nil)

type ReviewRepository struct {
	pool *pgxpool.Pool
}

func NewReviewRepository(pool *pgxpool.Pool) *ReviewRepository {
	return &ReviewRepository{pool: pool}
}

func (r *ReviewRepository) Create(ctx context.Context, rv *domain.Review) error {
	err := conn(ctx, r.pool).QueryRow(ctx, queryReviewCreate,
		rv.UserID, rv.ProductID, rv.Rating, rv.Comment,
	).Scan(&rv.ID, &rv.CreatedAt)
	if err != nil {
		if _, ok := uniqueViolation(err); ok {
			return domain.ErrAlreadyReviewed
		}
		if isForeignKeyViolation(err) {
			return domain.ErrNotFound
		}
	}
	return err
}

func (r *ReviewRepository) Update(ctx context.Context, userID, productID string, rating int, comment string) error {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryReviewUpdate, userID, productID, rating, comment)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ReviewRepository) Delete(ctx context.Context, id string) error {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryReviewDelete, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ReviewRepository) ListByProduct(ctx context.Context, productID string, page, pageSize int) (*domain.ReviewPage, error) {
	db := conn(ctx, r.pool)

	var total int
	if err := db.QueryRow(ctx, queryReviewCount, productID).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := db.Query(ctx, queryReviewList, productID, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := &domain.ReviewPage{Items: []domain.Review{}, Page: page, PageSize: pageSize, Total: total}
	for rows.Next() {
		var rv domain.Review
		if err := rows.Scan(&rv.ID, &rv.UserID, &rv.UserName, &rv.ProductID, &rv.Rating, &rv.Comment, &rv.CreatedAt); err != nil {
			return nil, err
		}
		out.Items = append(out.Items, rv)
	}
	return out, rows.Err()
}

func (r *ReviewRepository) Summary(ctx context.Context, productID string) (domain.ReviewSummary, error) {
	var s domain.ReviewSummary
	err := conn(ctx, r.pool).QueryRow(ctx, queryReviewSummary, productID).Scan(&s.Count, &s.Average)
	return s, err
}

func (r *ReviewRepository) HasDeliveredPurchase(ctx context.Context, userID, productID string) (bool, error) {
	var ok bool
	err := conn(ctx, r.pool).QueryRow(ctx, queryReviewHasPurchase, userID, productID).Scan(&ok)
	return ok, err
}
