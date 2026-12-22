package usecase

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"regexp"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

const (
	MaxCartLines    = 50
	maxLineQuantity = 100
)

var guestTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// ValidGuestToken tells whether s looks like a token made by this service.
func ValidGuestToken(s string) bool { return guestTokenPattern.MatchString(s) }

func newGuestToken() (string, error) {
	b := make([]byte, 32) // 256 random bits, 43 characters when written in base64
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// CartOwner says whose cart a request is about: a logged-in user, or a guest with a token.
// With neither, the owner is a visitor who has no cart yet.
type CartOwner struct {
	UserID     string
	GuestToken string
}

// CartView is a cart as shown to the customer. GuestToken is set for guests: the client
// must keep it and send it back to reach the same cart.
type CartView struct {
	Cart       *domain.Cart
	GuestToken string
}

// cartStore hides where a cart lives, so every rule is written once for both kinds of cart.
type cartStore interface {
	load(ctx context.Context) (*domain.Cart, error)
	add(ctx context.Context, variantID string, qty int) error
	set(ctx context.Context, variantID string, qty int) error
	remove(ctx context.Context, variantID string) error
	clear(ctx context.Context) error
}

type userStore struct {
	carts  repository.CartRepository
	userID string
	cartID string
}

func (u *userStore) load(ctx context.Context) (*domain.Cart, error) {
	return u.carts.GetOrCreate(ctx, u.userID)
}
func (u *userStore) add(ctx context.Context, variantID string, qty int) error {
	return u.carts.AddItem(ctx, u.cartID, variantID, qty)
}
func (u *userStore) set(ctx context.Context, variantID string, qty int) error {
	return u.carts.SetQuantity(ctx, u.cartID, variantID, qty)
}
func (u *userStore) remove(ctx context.Context, variantID string) error {
	return u.carts.RemoveItem(ctx, u.cartID, variantID)
}
func (u *userStore) clear(ctx context.Context) error { return u.carts.Clear(ctx, u.cartID) }

type guestStore struct {
	carts  repository.CartRepository
	guests repository.GuestCartRepository
	token  string
}

func (g *guestStore) load(ctx context.Context) (*domain.Cart, error) {
	lines, err := g.guests.Get(ctx, g.token)
	if err != nil {
		return nil, err
	}
	items, err := g.carts.DescribeLines(ctx, lines)
	if err != nil {
		return nil, err
	}
	return &domain.Cart{Items: items}, nil
}
func (g *guestStore) add(ctx context.Context, variantID string, qty int) error {
	return g.guests.Add(ctx, g.token, variantID, qty)
}
func (g *guestStore) set(ctx context.Context, variantID string, qty int) error {
	return g.guests.Set(ctx, g.token, variantID, qty)
}
func (g *guestStore) remove(ctx context.Context, variantID string) error {
	return g.guests.Remove(ctx, g.token, variantID)
}
func (g *guestStore) clear(ctx context.Context) error { return g.guests.Clear(ctx, g.token) }

// CartService contains the cart rules.
type CartService struct {
	carts  repository.CartRepository
	guests repository.GuestCartRepository
	log    *slog.Logger
}

func NewCartService(carts repository.CartRepository, guests repository.GuestCartRepository, log *slog.Logger) *CartService {
	return &CartService{carts: carts, guests: guests, log: log}
}

func emptyView() *CartView {
	return &CartView{Cart: &domain.Cart{Items: []domain.CartItem{}}}
}

// storeFor picks the cart of the owner. With create set, a guest without a token gets a new one.
// It returns a nil store for a guest who has no cart and may not create one.
func (s *CartService) storeFor(ctx context.Context, o CartOwner, create bool) (cartStore, string, error) {
	if o.UserID != "" {
		cart, err := s.carts.GetOrCreate(ctx, o.UserID)
		if err != nil {
			return nil, "", err
		}
		return &userStore{carts: s.carts, userID: o.UserID, cartID: cart.ID}, "", nil
	}

	token := o.GuestToken
	if token == "" {
		if !create {
			return nil, "", nil
		}
		t, err := newGuestToken()
		if err != nil {
			return nil, "", err
		}
		token = t
	}
	return &guestStore{carts: s.carts, guests: s.guests, token: token}, token, nil
}

func (s *CartService) view(ctx context.Context, st cartStore, token string) (*CartView, error) {
	cart, err := st.load(ctx)
	if err != nil {
		return nil, err
	}
	return &CartView{Cart: cart, GuestToken: token}, nil
}

func findItem(cart *domain.Cart, variantID string) *domain.CartItem {
	for i := range cart.Items {
		if cart.Items[i].VariantID == variantID {
			return &cart.Items[i]
		}
	}
	return nil
}

func (s *CartService) Get(ctx context.Context, o CartOwner) (*CartView, error) {
	st, token, err := s.storeFor(ctx, o, false)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return emptyView(), nil
	}
	return s.view(ctx, st, token)
}

// AddItem adds a piece of a variant. The total for that variant may not exceed its stock.
func (s *CartService) AddItem(ctx context.Context, o CartOwner, variantID string, qty int) (*CartView, error) {
	if qty < 1 || qty > maxLineQuantity {
		return nil, domain.ErrInvalidQuantity
	}
	st, token, err := s.storeFor(ctx, o, true)
	if err != nil {
		return nil, err
	}
	cart, err := st.load(ctx)
	if err != nil {
		return nil, err
	}

	existing := findItem(cart, variantID)
	if existing == nil && len(cart.Items) >= MaxCartLines {
		return nil, domain.ErrCartFull
	}

	described, err := s.carts.DescribeLines(ctx, []domain.CartLine{{VariantID: variantID, Quantity: 1}})
	if err != nil {
		return nil, err
	}
	if len(described) == 0 || !described[0].Available {
		return nil, domain.ErrNotFound
	}
	total := qty
	if existing != nil {
		total += existing.Quantity
	}
	if total > described[0].Stock {
		return nil, domain.ErrOutOfStock
	}

	if err := st.add(ctx, variantID, qty); err != nil {
		return nil, err
	}
	return s.view(ctx, st, token)
}

// SetQuantity replaces the quantity of a line that is already in the cart.
func (s *CartService) SetQuantity(ctx context.Context, o CartOwner, variantID string, qty int) (*CartView, error) {
	if qty < 1 || qty > maxLineQuantity {
		return nil, domain.ErrInvalidQuantity
	}
	st, token, err := s.storeFor(ctx, o, false)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, domain.ErrNotFound
	}
	cart, err := st.load(ctx)
	if err != nil {
		return nil, err
	}
	item := findItem(cart, variantID)
	if item == nil {
		return nil, domain.ErrNotFound
	}
	if !item.Available || qty > item.Stock {
		return nil, domain.ErrOutOfStock
	}

	if err := st.set(ctx, variantID, qty); err != nil {
		return nil, err
	}
	return s.view(ctx, st, token)
}

func (s *CartService) RemoveItem(ctx context.Context, o CartOwner, variantID string) (*CartView, error) {
	st, token, err := s.storeFor(ctx, o, false)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, domain.ErrNotFound
	}
	if err := st.remove(ctx, variantID); err != nil {
		return nil, err
	}
	return s.view(ctx, st, token)
}

func (s *CartService) Clear(ctx context.Context, o CartOwner) (*CartView, error) {
	st, token, err := s.storeFor(ctx, o, false)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return emptyView(), nil
	}
	if err := st.clear(ctx); err != nil {
		return nil, err
	}
	return s.view(ctx, st, token)
}

// Merge moves the lines of a guest cart into the cart of the user who just logged in.
// Lines that cannot be bought any more are dropped, and quantities are capped at 100.
// The guest cart is deleted afterwards.
func (s *CartService) Merge(ctx context.Context, userID, guestToken string) (*CartView, error) {
	cart, err := s.carts.GetOrCreate(ctx, userID)
	if err != nil {
		return nil, err
	}
	if guestToken == "" {
		return &CartView{Cart: cart}, nil
	}

	lines, err := s.guests.Get(ctx, guestToken)
	if err != nil {
		return nil, err
	}
	if len(lines) > 0 {
		if err := s.carts.Merge(ctx, cart.ID, lines); err != nil {
			return nil, err
		}
	}
	// If this fails the guest cart simply expires; the merge itself already succeeded.
	if err := s.guests.Clear(ctx, guestToken); err != nil {
		s.log.Warn("could not delete merged guest cart", "error", err)
	}

	merged, err := s.carts.GetOrCreate(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &CartView{Cart: merged}, nil
}
