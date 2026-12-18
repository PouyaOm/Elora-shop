package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const (
	couponColumns = "id::text, code, discount_type, discount_value, min_purchase, expires_at, usage_limit, used_count, is_active, created_at"

	queryCouponCreate = "INSERT INTO coupons (code, discount_type, discount_value, min_purchase, expires_at, usage_limit, is_active) " +
		"VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id::text, used_count, created_at"

	queryCouponFindByID = "SELECT " + couponColumns + " FROM coupons WHERE id = $1::uuid AND deleted_at IS NULL"

	queryCouponFindByCode = "SELECT " + couponColumns + " FROM coupons WHERE lower(code) = lower($1) AND deleted_at IS NULL"

	queryCouponList = "SELECT " + couponColumns + " FROM coupons WHERE deleted_at IS NULL ORDER BY created_at DESC, id"

	queryCouponUpdate = "UPDATE coupons SET code = $2, discount_type = $3, discount_value = $4, min_purchase = $5, " +
		"expires_at = $6, usage_limit = $7, is_active = $8, updated_at = now() " +
		"WHERE id = $1::uuid AND deleted_at IS NULL"

	queryCouponSoftDelete = "UPDATE coupons SET deleted_at = now() WHERE id = $1::uuid AND deleted_at IS NULL"

	queryCouponIncrement = "UPDATE coupons SET used_count = used_count + 1, updated_at = now() " +
		"WHERE id = $1::uuid AND deleted_at IS NULL AND is_active AND (usage_limit IS NULL OR used_count < usage_limit)"

	queryCouponDecrement = "UPDATE coupons SET used_count = GREATEST(used_count - 1, 0), updated_at = now() WHERE id = $1::uuid"
)

var _ repository.CouponRepository = (*CouponRepository)(nil)

type CouponRepository struct {
	pool *pgxpool.Pool
}

func NewCouponRepository(pool *pgxpool.Pool) *CouponRepository {
	return &CouponRepository{pool: pool}
}

func scanCoupon(row pgx.Row) (*domain.Coupon, error) {
	var c domain.Coupon
	var kind string
	if err := row.Scan(&c.ID, &c.Code, &kind, &c.Value, &c.MinPurchase, &c.ExpiresAt,
		&c.UsageLimit, &c.UsedCount, &c.Active, &c.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	c.Type = domain.CouponType(kind)
	return &c, nil
}

func mapCouponError(err error) error {
	if _, ok := uniqueViolation(err); ok {
		return domain.ErrCouponCodeTaken
	}
	return err
}

func (r *CouponRepository) Create(ctx context.Context, c *domain.Coupon) error {
	err := conn(ctx, r.pool).QueryRow(ctx, queryCouponCreate,
		c.Code, string(c.Type), c.Value, c.MinPurchase, c.ExpiresAt, c.UsageLimit, c.Active,
	).Scan(&c.ID, &c.UsedCount, &c.CreatedAt)
	return mapCouponError(err)
}

func (r *CouponRepository) FindByID(ctx context.Context, id string) (*domain.Coupon, error) {
	return scanCoupon(conn(ctx, r.pool).QueryRow(ctx, queryCouponFindByID, id))
}

func (r *CouponRepository) FindByCode(ctx context.Context, code string) (*domain.Coupon, error) {
	return scanCoupon(conn(ctx, r.pool).QueryRow(ctx, queryCouponFindByCode, code))
}

func (r *CouponRepository) List(ctx context.Context) ([]domain.Coupon, error) {
	rows, err := conn(ctx, r.pool).Query(ctx, queryCouponList)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Coupon{}
	for rows.Next() {
		c, err := scanCoupon(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (r *CouponRepository) Update(ctx context.Context, c *domain.Coupon) error {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryCouponUpdate,
		c.ID, c.Code, string(c.Type), c.Value, c.MinPurchase, c.ExpiresAt, c.UsageLimit, c.Active)
	if err != nil {
		return mapCouponError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CouponRepository) SoftDelete(ctx context.Context, id string) error {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryCouponSoftDelete, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CouponRepository) IncrementUsage(ctx context.Context, id string) (bool, error) {
	tag, err := conn(ctx, r.pool).Exec(ctx, queryCouponIncrement, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *CouponRepository) DecrementUsage(ctx context.Context, id string) error {
	_, err := conn(ctx, r.pool).Exec(ctx, queryCouponDecrement, id)
	return err
}
