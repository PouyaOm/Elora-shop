package integration

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository/postgres"
)

const ghostID = "00000000-0000-0000-0000-000000000000"

// shop bundles every repository on one test database, plus a category to put products in.
type shop struct {
	pool     *pgxpool.Pool
	catalog  catalogRepos
	users    *postgres.UserRepository
	carts    *postgres.CartRepository
	coupons  *postgres.CouponRepository
	stock    *postgres.StockRepository
	orders   *postgres.OrderRepository
	reviews  *postgres.ReviewRepository
	reports  *postgres.ReportRepository
	tx       *postgres.TxManager
	category *domain.Category
}

func newShop(t *testing.T) *shop {
	pool := testPool(t)
	s := &shop{
		pool:    pool,
		catalog: newCatalogRepos(pool),
		users:   postgres.NewUserRepository(pool),
		carts:   postgres.NewCartRepository(pool),
		coupons: postgres.NewCouponRepository(pool),
		stock:   postgres.NewStockRepository(pool),
		orders:  postgres.NewOrderRepository(pool),
		reviews: postgres.NewReviewRepository(pool),
		reports: postgres.NewReportRepository(pool),
		tx:      postgres.NewTxManager(pool),
	}
	s.category = s.catalog.category(t, "Dresses", "dresses", nil)
	return s
}

func (s *shop) user(t *testing.T, email string) *domain.User {
	u := newUser(email, domain.RoleCustomer)
	require.NoError(t, s.users.Create(context.Background(), u))
	return u
}

func (s *shop) product(t *testing.T, name string, status domain.ProductStatus) *domain.Product {
	return s.catalog.product(t, s.category.ID, name, status)
}

func (s *shop) stockOf(t *testing.T, variantID string) int {
	var n int
	err := s.pool.QueryRow(context.Background(),
		"SELECT stock FROM product_variants WHERE id = $1::uuid", variantID).Scan(&n)
	require.NoError(t, err)
	return n
}

func (s *shop) orderCount(t *testing.T) int {
	var n int
	require.NoError(t, s.pool.QueryRow(context.Background(), "SELECT count(*) FROM orders").Scan(&n))
	return n
}

// placeOrder does what the order usecase will do: in one transaction it locks the variants,
// checks and decreases stock, applies the coupon and saves the order with its items.
// lines maps a variant id to the quantity.
func (s *shop) placeOrder(ctx context.Context, userID string, lines map[string]int, coupon *domain.Coupon) (*domain.Order, error) {
	var order *domain.Order
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		ids := make([]string, 0, len(lines))
		for id := range lines {
			ids = append(ids, id)
		}
		variants, err := s.stock.LockVariants(ctx, ids)
		if err != nil {
			return err
		}
		if len(variants) != len(lines) {
			return domain.ErrNotFound
		}

		o := &domain.Order{
			UserID: userID,
			Status: domain.OrderPending,
			Shipping: domain.ShippingAddress{
				Name: "Sara Ahmadi", Phone: "09120000000", City: "Hamedan",
				Address: "Some street 1", PostalCode: "6517000000",
			},
		}
		for _, v := range variants {
			qty := lines[v.VariantID]
			if !v.Available || v.Stock < qty {
				return domain.ErrOutOfStock
			}
			if err := s.stock.Decrease(ctx, v.VariantID, qty); err != nil {
				return err
			}
			o.Items = append(o.Items, domain.OrderItem{
				ProductID: v.ProductID, VariantID: v.VariantID, ProductName: v.ProductName,
				Size: v.Size, Color: v.Color, SKU: v.SKU, UnitPrice: v.UnitPrice, Quantity: qty,
			})
			o.Subtotal += v.UnitPrice * int64(qty)
		}

		if coupon != nil {
			if err := coupon.Check(time.Now(), o.Subtotal); err != nil {
				return err
			}
			ok, err := s.coupons.IncrementUsage(ctx, coupon.ID)
			if err != nil {
				return err
			}
			if !ok {
				return domain.ErrCouponExhausted
			}
			o.CouponID = &coupon.ID
			o.CouponCode = &coupon.Code
			o.DiscountAmount = coupon.Discount(o.Subtotal)
		}
		o.Total = o.Subtotal - o.DiscountAmount

		if err := s.orders.Create(ctx, o); err != nil {
			return err
		}
		order = o
		return nil
	})
	return order, err
}
