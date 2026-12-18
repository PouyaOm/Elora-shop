package integration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

func TestReviewCreateListAndSummary(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	sara := s.user(t, "sara@example.com")
	mina := s.user(t, "mina@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	other := s.product(t, "Silk top", domain.ProductActive)

	require.NoError(t, s.reviews.Create(ctx, &domain.Review{UserID: sara.ID, ProductID: p.ID, Rating: 5, Comment: "Lovely"}))
	require.NoError(t, s.reviews.Create(ctx, &domain.Review{UserID: mina.ID, ProductID: p.ID, Rating: 4, Comment: "Good"}))

	sum, err := s.reviews.Summary(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, sum.Count)
	assert.InDelta(t, 4.5, sum.Average, 0.0001)

	empty, err := s.reviews.Summary(ctx, other.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, empty.Count)
	assert.Equal(t, 0.0, empty.Average)

	page, err := s.reviews.ListByProduct(ctx, p.ID, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total)
	require.Len(t, page.Items, 2)
	assert.Equal(t, "Sara Ahmadi", page.Items[0].UserName)

	second, err := s.reviews.ListByProduct(ctx, p.ID, 2, 1)
	require.NoError(t, err)
	assert.Len(t, second.Items, 1)
	assert.Equal(t, 2, second.Total)
}

func TestReviewRules(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	sara := s.user(t, "sara@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	rv := &domain.Review{UserID: sara.ID, ProductID: p.ID, Rating: 5, Comment: "Lovely"}
	require.NoError(t, s.reviews.Create(ctx, rv))
	assert.NotEmpty(t, rv.ID)

	// One review per user and product.
	again := &domain.Review{UserID: sara.ID, ProductID: p.ID, Rating: 4}
	require.ErrorIs(t, s.reviews.Create(ctx, again), domain.ErrAlreadyReviewed)

	// Rating must be 1 to 5, and the product must exist.
	require.Error(t, s.reviews.Create(ctx, &domain.Review{UserID: sara.ID, ProductID: s.product(t, "Other", domain.ProductActive).ID, Rating: 6}))
	require.ErrorIs(t, s.reviews.Create(ctx, &domain.Review{UserID: sara.ID, ProductID: ghostID, Rating: 3}), domain.ErrNotFound)

	require.NoError(t, s.reviews.Update(ctx, sara.ID, p.ID, 3, "Changed my mind"))
	require.ErrorIs(t, s.reviews.Update(ctx, sara.ID, ghostID, 3, "x"), domain.ErrNotFound)
	page, err := s.reviews.ListByProduct(ctx, p.ID, 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 3, page.Items[0].Rating)
	assert.Equal(t, "Changed my mind", page.Items[0].Comment)

	require.NoError(t, s.reviews.Delete(ctx, rv.ID))
	require.ErrorIs(t, s.reviews.Delete(ctx, rv.ID), domain.ErrNotFound)
}

func TestOnlyDeliveredOrdersAllowReviews(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	sara := s.user(t, "sara@example.com")
	mina := s.user(t, "mina@example.com")
	p := s.product(t, "Floral dress", domain.ProductActive)
	v := s.catalog.variant(t, p.ID, "M", "Red", "F-M-R", 5)
	placed, err := s.placeOrder(ctx, sara.ID, map[string]int{v.ID: 1}, nil)
	require.NoError(t, err)

	has, err := s.reviews.HasDeliveredPurchase(ctx, sara.ID, p.ID)
	require.NoError(t, err)
	assert.False(t, has, "the order is still pending")

	for _, step := range [][2]domain.OrderStatus{
		{domain.OrderPending, domain.OrderConfirmed},
		{domain.OrderConfirmed, domain.OrderShipped},
		{domain.OrderShipped, domain.OrderDelivered},
	} {
		ok, err := s.orders.UpdateStatus(ctx, placed.ID, step[0], step[1])
		require.NoError(t, err)
		require.True(t, ok)
	}

	has, err = s.reviews.HasDeliveredPurchase(ctx, sara.ID, p.ID)
	require.NoError(t, err)
	assert.True(t, has)
	has, err = s.reviews.HasDeliveredPurchase(ctx, mina.ID, p.ID)
	require.NoError(t, err)
	assert.False(t, has, "another user did not buy it")
}
