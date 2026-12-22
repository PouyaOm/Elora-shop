package usecase

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

var (
	mobilePattern = regexp.MustCompile(`^09\d{9}$`)
	postalPattern = regexp.MustCompile(`^\d{10}$`)
)

type ShippingInput struct {
	Name       string
	Phone      string
	City       string
	Address    string
	PostalCode string
}

type CreateOrderInput struct {
	UserID     string
	Shipping   ShippingInput
	CouponCode string
}

type OrderService struct {
	tx      repository.TxManager
	carts   repository.CartRepository
	stock   repository.StockRepository
	orders  repository.OrderRepository
	coupons repository.CouponRepository
	now     func() time.Time
}

func NewOrderService(
	tx repository.TxManager,
	carts repository.CartRepository,
	stock repository.StockRepository,
	orders repository.OrderRepository,
	coupons repository.CouponRepository,
) *OrderService {
	return &OrderService{tx: tx, carts: carts, stock: stock, orders: orders, coupons: coupons, now: time.Now}
}

func (s *OrderService) WithClock(now func() time.Time) *OrderService {
	s.now = now
	return s
}

// ---------- input cleaning ----------

// normalizeDigits turns Persian digits into ASCII digits.
func normalizeDigits(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + (r - '۰')
		case r >= '٠' && r <= '٩':
			return '0' + (r - '٠')
		}
		return r
	}, s)
}

// onlyDigits keeps the digits of s, after turning Persian digits into ASCII ones.
func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, normalizeDigits(s))
}

// normalizePhone writes an Iranian mobile number as 09xxxxxxxxx.
// Spaces and dashes are removed, and the +98, 0098 and 98 prefixes become 0.
func normalizePhone(s string) string {
	p := onlyDigits(s)
	switch {
	case strings.HasPrefix(p, "0098"):
		p = "0" + p[4:]
	case strings.HasPrefix(p, "98") && len(p) == 12:
		p = "0" + p[2:]
	}
	return p
}

func validateShipping(in ShippingInput) (domain.ShippingAddress, error) {
	fields := map[string]string{}
	addr := domain.ShippingAddress{
		Name:       strings.TrimSpace(in.Name),
		Phone:      normalizePhone(in.Phone),
		City:       strings.TrimSpace(in.City),
		Address:    strings.TrimSpace(in.Address),
		PostalCode: onlyDigits(in.PostalCode),
	}
	if n := utf8.RuneCountInString(addr.Name); n < 2 || n > 100 {
		fields["name"] = "نام گیرنده باید بین ۲ تا ۱۰۰ نویسه باشد"
	}
	if !mobilePattern.MatchString(addr.Phone) {
		fields["phone"] = "شماره‌ی موبایل معتبر نیست (مثال: 09121234567)"
	}
	if n := utf8.RuneCountInString(addr.City); n < 2 || n > 60 {
		fields["city"] = "نام شهر باید بین ۲ تا ۶۰ نویسه باشد"
	}
	if n := utf8.RuneCountInString(addr.Address); n < 5 || n > 300 {
		fields["address"] = "آدرس باید بین ۵ تا ۳۰۰ نویسه باشد"
	}
	if !postalPattern.MatchString(addr.PostalCode) {
		fields["postalCode"] = "کد پستی باید ۱۰ رقم باشد"
	}
	if len(fields) > 0 {
		return domain.ShippingAddress{}, &domain.ValidationError{Fields: fields}
	}
	return addr, nil
}

// ---------- placing an order ----------

// Create turns the user's cart into an order. In one transaction it locks the variants, checks the
// stock of every line, takes the stock, applies the coupon, saves the order with a snapshot of
// every item (name, size, color, price) and empties the cart. If anything fails, nothing is saved.
// Prices always come from the database at this moment, never from the cart.
func (s *OrderService) Create(ctx context.Context, in CreateOrderInput) (*domain.Order, error) {
	shipping, err := validateShipping(in.Shipping)
	if err != nil {
		return nil, err
	}

	var placed *domain.Order
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		cart, err := s.carts.GetOrCreate(ctx, in.UserID)
		if err != nil {
			return err
		}
		if len(cart.Items) == 0 {
			return domain.ErrEmptyCart
		}

		ids := make([]string, 0, len(cart.Items))
		for _, line := range cart.Items {
			ids = append(ids, line.VariantID)
		}
		locked, err := s.stock.LockVariants(ctx, ids)
		if err != nil {
			return err
		}
		byID := make(map[string]domain.OrderableVariant, len(locked))
		for _, v := range locked {
			byID[v.VariantID] = v
		}

		order := &domain.Order{UserID: in.UserID, Status: domain.OrderPending, Shipping: shipping}
		var problems []domain.StockProblem
		for _, line := range cart.Items {
			v, ok := byID[line.VariantID]
			switch {
			case !ok || !v.Available:
				problems = append(problems, domain.StockProblem{
					VariantID: line.VariantID, ProductName: line.ProductName, Size: line.Size, Color: line.Color,
					Requested: line.Quantity, Unavailable: true,
				})
			case v.Stock < line.Quantity:
				problems = append(problems, domain.StockProblem{
					VariantID: line.VariantID, ProductName: v.ProductName, Size: v.Size, Color: v.Color,
					Requested: line.Quantity, InStock: v.Stock,
				})
			default:
				order.Items = append(order.Items, domain.OrderItem{
					ProductID: v.ProductID, VariantID: v.VariantID, ProductName: v.ProductName,
					Size: v.Size, Color: v.Color, SKU: v.SKU, UnitPrice: v.UnitPrice, Quantity: line.Quantity,
				})
				order.Subtotal += v.UnitPrice * int64(line.Quantity)
			}
		}
		if len(problems) > 0 {
			return &domain.StockError{Problems: problems}
		}

		for _, it := range order.Items {
			if err := s.stock.Decrease(ctx, it.VariantID, it.Quantity); err != nil {
				return err
			}
		}
		if err := s.applyCoupon(ctx, order, in.CouponCode); err != nil {
			return err
		}
		order.Total = order.Subtotal - order.DiscountAmount

		if err := s.orders.Create(ctx, order); err != nil {
			return err
		}
		if err := s.carts.Clear(ctx, cart.ID); err != nil {
			return err
		}
		placed = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return placed, nil
}

func (s *OrderService) applyCoupon(ctx context.Context, order *domain.Order, code string) error {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil
	}
	coupon, err := s.coupons.FindByCode(ctx, code)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrCouponInvalid
	}
	if err != nil {
		return err
	}
	if err := coupon.Check(s.now(), order.Subtotal); err != nil {
		return err
	}
	used, err := s.coupons.IncrementUsage(ctx, coupon.ID)
	if err != nil {
		return err
	}
	if !used {
		return domain.ErrCouponExhausted 
	}
	order.CouponID = &coupon.ID
	order.CouponCode = &coupon.Code
	order.DiscountAmount = coupon.Discount(order.Subtotal)
	return nil
}

// ---------- reading ----------

func (s *OrderService) ListMine(ctx context.Context, userID, status string, page, size int) (*domain.OrderPage, error) {
	page, size = normalizePaging(page, size, 20, 50)
	return s.orders.List(ctx, domain.OrderFilter{Page: page, PageSize: size, UserID: userID, Status: status})
}

func (s *OrderService) GetMine(ctx context.Context, userID, orderID string) (*domain.Order, error) {
	o, err := s.orders.FindByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if o.UserID != userID {
		return nil, domain.ErrNotFound
	}
	return o, nil
}

func (s *OrderService) ListAll(ctx context.Context, f domain.OrderFilter) (*domain.OrderPage, error) {
	f.Page, f.PageSize = normalizePaging(f.Page, f.PageSize, 20, 50)
	return s.orders.List(ctx, f)
}

func (s *OrderService) Get(ctx context.Context, orderID string) (*domain.Order, error) {
	return s.orders.FindByID(ctx, orderID)
}

// ---------- changing the status ----------

// Cancel lets a customer cancel their own order while it is pending or confirmed.
func (s *OrderService) Cancel(ctx context.Context, userID, orderID string) (*domain.Order, error) {
	return s.changeStatus(ctx, orderID, domain.OrderCancelled, userID)
}

// SetStatus is the admin's way to move an order forward (or to cancel it).
func (s *OrderService) SetStatus(ctx context.Context, orderID string, to domain.OrderStatus) (*domain.Order, error) {
	if !to.Valid() {
		return nil, domain.ErrInvalidStatusChange
	}
	return s.changeStatus(ctx, orderID, to, "")
}

// changeStatus moves an order to a new status if the rules allow it. When the order is cancelled,
// the stock and the coupon use are given back in the same transaction. The status update only
// succeeds from the status that was read, so two simultaneous cancellations cannot both restore stock.
// A non-empty owner makes the order invisible to everyone else.
func (s *OrderService) changeStatus(ctx context.Context, orderID string, to domain.OrderStatus, owner string) (*domain.Order, error) {
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		order, err := s.orders.FindByID(ctx, orderID)
		if err != nil {
			return err
		}
		if owner != "" && order.UserID != owner {
			return domain.ErrNotFound
		}
		if !domain.CanTransition(order.Status, to) {
			return domain.ErrInvalidStatusChange
		}
		changed, err := s.orders.UpdateStatus(ctx, orderID, order.Status, to)
		if err != nil {
			return err
		}
		if !changed {
			return domain.ErrInvalidStatusChange
		}
		if to != domain.OrderCancelled {
			return nil
		}

		items := append([]domain.OrderItem(nil), order.Items...)
		sort.Slice(items, func(i, j int) bool { return items[i].VariantID < items[j].VariantID })
		for _, it := range items {
			if err := s.stock.Increase(ctx, it.VariantID, it.Quantity); err != nil {
				return err
			}
		}
		if order.CouponID != nil {
			return s.coupons.DecrementUsage(ctx, *order.CouponID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.orders.FindByID(ctx, orderID)
}
