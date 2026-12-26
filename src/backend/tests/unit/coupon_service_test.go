package unit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

// ---------- fakes ----------

// couponStore behaves like the coupon table: codes are unique ignoring case,
// and an update never changes the number of uses.
type couponStore struct {
	byID            map[string]*domain.Coupon
	n               int
	findByCodeCalls int
}

func newCouponStore() *couponStore { return &couponStore{byID: map[string]*domain.Coupon{}} }

func (s *couponStore) taken(code, exceptID string) bool {
	for id, c := range s.byID {
		if id != exceptID && strings.EqualFold(c.Code, code) {
			return true
		}
	}
	return false
}

func (s *couponStore) Create(_ context.Context, c *domain.Coupon) error {
	if s.taken(c.Code, "") {
		return domain.ErrCouponCodeTaken
	}
	s.n++
	c.ID = fmt.Sprintf("coupon-%d", s.n)
	c.UsedCount = 0
	c.CreatedAt = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	stored := *c
	s.byID[c.ID] = &stored
	return nil
}

func (s *couponStore) FindByID(_ context.Context, id string) (*domain.Coupon, error) {
	c, ok := s.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	copied := *c
	return &copied, nil
}

func (s *couponStore) FindByCode(_ context.Context, code string) (*domain.Coupon, error) {
	s.findByCodeCalls++
	for _, c := range s.byID {
		if strings.EqualFold(c.Code, code) {
			copied := *c
			return &copied, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (s *couponStore) List(context.Context) ([]domain.Coupon, error) {
	ids := make([]string, 0, len(s.byID))
	for id := range s.byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []domain.Coupon{}
	for _, id := range ids {
		out = append(out, *s.byID[id])
	}
	return out, nil
}

func (s *couponStore) Update(_ context.Context, c *domain.Coupon) error {
	old, ok := s.byID[c.ID]
	if !ok {
		return domain.ErrNotFound
	}
	if s.taken(c.Code, c.ID) {
		return domain.ErrCouponCodeTaken
	}
	stored := *c
	stored.UsedCount, stored.CreatedAt = old.UsedCount, old.CreatedAt
	s.byID[c.ID] = &stored
	return nil
}

func (s *couponStore) SoftDelete(_ context.Context, id string) error {
	if _, ok := s.byID[id]; !ok {
		return domain.ErrNotFound
	}
	delete(s.byID, id)
	return nil
}

func (s *couponStore) IncrementUsage(context.Context, string) (bool, error) { return true, nil }
func (s *couponStore) DecrementUsage(context.Context, string) error           { return nil }

type brokenLimiter struct{}

func (brokenLimiter) Blocked(context.Context, string) (bool, error) { return false, errors.New("redis is down") }
func (brokenLimiter) RecordFailure(context.Context, string) error   { return errors.New("redis is down") }
func (brokenLimiter) Reset(context.Context, string) error            { return errors.New("redis is down") }

// ---------- environment ----------

var couponNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type couponEnv struct {
	store   *couponStore
	limiter *fakeLimiter
	svc     *usecase.CouponService
}

func newCouponEnv() *couponEnv {
	e := &couponEnv{store: newCouponStore(), limiter: &fakeLimiter{}}
	e.svc = usecase.NewCouponService(e.store, e.limiter, slog.New(slog.NewTextHandler(io.Discard, nil))).
		WithClock(func() time.Time { return couponNow })
	return e
}

func validCouponInput() usecase.CouponInput {
	return usecase.CouponInput{Code: "spring-10", Type: domain.CouponPercent, Value: 10, MinPurchase: 500000}
}

func (e *couponEnv) create(t *testing.T, change func(in *usecase.CouponInput)) *domain.Coupon {
	in := validCouponInput()
	if change != nil {
		change(&in)
	}
	c, err := e.svc.Create(ctx, in)
	require.NoError(t, err)
	return c
}

func boolPtr(b bool) *bool { return &b }

// ---------- admin: create ----------

func TestCouponIsCreatedActiveWithACleanCode(t *testing.T) {
	e := newCouponEnv()

	c := e.create(t, func(in *usecase.CouponInput) { in.Code = "  spring-10 " })

	assert.NotEmpty(t, c.ID)
	assert.Equal(t, "SPRING-10", c.Code)
	assert.True(t, c.Active)
	assert.Equal(t, 0, c.UsedCount)
}

func TestCouponCodeMayBePersian(t *testing.T) {
	e := newCouponEnv()

	c := e.create(t, func(in *usecase.CouponInput) { in.Code = "بهار-۱۴۰۵" })

	assert.Equal(t, "بهار-۱۴۰۵", c.Code)
}

func TestCouponCanBeCreatedSwitchedOff(t *testing.T) {
	e := newCouponEnv()

	c := e.create(t, func(in *usecase.CouponInput) { in.Active = boolPtr(false) })

	assert.False(t, c.Active)
}

func TestCouponCreateRejectsBadInput(t *testing.T) {
	past := couponNow.Add(-time.Hour)
	cases := []struct {
		name   string
		change func(in *usecase.CouponInput)
		field  string
	}{
		{"too short a code", func(in *usecase.CouponInput) { in.Code = "ab" }, "code"},
		{"space in the code", func(in *usecase.CouponInput) { in.Code = "bad code" }, "code"},
		{"symbols in the code", func(in *usecase.CouponInput) { in.Code = "a!b#c" }, "code"},
		{"too long a code", func(in *usecase.CouponInput) { in.Code = strings.Repeat("A", 41) }, "code"},
		{"percent of zero", func(in *usecase.CouponInput) { in.Value = 0 }, "discountValue"},
		{"percent above 100", func(in *usecase.CouponInput) { in.Value = 101 }, "discountValue"},
		{"fixed amount of zero", func(in *usecase.CouponInput) { in.Type, in.Value = domain.CouponFixed, 0 }, "discountValue"},
		{"unknown type", func(in *usecase.CouponInput) { in.Type = "weird" }, "discountType"},
		{"negative minimum", func(in *usecase.CouponInput) { in.MinPurchase = -1 }, "minPurchase"},
		{"already ended", func(in *usecase.CouponInput) { in.ExpiresAt = &past }, "expiresAt"},
		{"limit of zero", func(in *usecase.CouponInput) { in.UsageLimit = ptrInt(0) }, "usageLimit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newCouponEnv()
			in := validCouponInput()
			tc.change(&in)

			_, err := e.svc.Create(ctx, in)

			var invalid *domain.ValidationError
			require.ErrorAs(t, err, &invalid)
			assert.Contains(t, invalid.Fields, tc.field)
			assert.Empty(t, e.store.byID, "nothing was saved")
		})
	}
}

func TestCouponCodeMustBeUniqueIgnoringCase(t *testing.T) {
	e := newCouponEnv()
	e.create(t, nil)

	_, err := e.svc.Create(ctx, usecase.CouponInput{Code: "Spring-10", Type: domain.CouponFixed, Value: 5000})

	require.ErrorIs(t, err, domain.ErrCouponCodeTaken)
}

// ---------- admin: update and delete ----------

func TestCouponUpdateKeepsTheSwitchWhenItIsLeftOut(t *testing.T) {
	e := newCouponEnv()
	c := e.create(t, func(in *usecase.CouponInput) { in.Active = boolPtr(false) })

	in := validCouponInput()
	in.Value = 20
	updated, err := e.svc.Update(ctx, c.ID, in)
	require.NoError(t, err)
	assert.False(t, updated.Active, "an update without isActive must not switch the coupon on")
	assert.Equal(t, int64(20), updated.Value)

	in.Active = boolPtr(true)
	updated, err = e.svc.Update(ctx, c.ID, in)
	require.NoError(t, err)
	assert.True(t, updated.Active)
}

func TestCouponUpdateKeepsTheNumberOfUses(t *testing.T) {
	e := newCouponEnv()
	c := e.create(t, nil)
	e.store.byID[c.ID].UsedCount = 4

	updated, err := e.svc.Update(ctx, c.ID, validCouponInput())

	require.NoError(t, err)
	assert.Equal(t, 4, updated.UsedCount)
}

func TestCouponLimitCannotGoBelowTheUsesSoFar(t *testing.T) {
	e := newCouponEnv()
	c := e.create(t, nil)
	e.store.byID[c.ID].UsedCount = 3
	in := validCouponInput()

	in.UsageLimit = ptrInt(2)
	_, err := e.svc.Update(ctx, c.ID, in)
	var invalid *domain.ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.Contains(t, invalid.Fields, "usageLimit")

	in.UsageLimit = ptrInt(3)
	updated, err := e.svc.Update(ctx, c.ID, in)
	require.NoError(t, err)
	assert.Equal(t, 3, *updated.UsageLimit)
}

func TestCouponUpdateMayKeepItsOwnCodeButNotTakeAnothers(t *testing.T) {
	e := newCouponEnv()
	first := e.create(t, nil)
	second := e.create(t, func(in *usecase.CouponInput) { in.Code = "SUMMER" })

	in := validCouponInput() // the code of the first coupon
	_, err := e.svc.Update(ctx, first.ID, in)
	require.NoError(t, err, "keeping its own code is fine")
	_, err = e.svc.Update(ctx, second.ID, in)
	require.ErrorIs(t, err, domain.ErrCouponCodeTaken)
}

func TestAnExistingCouponCanBeEndedWithAPastDate(t *testing.T) {
	e := newCouponEnv()
	c := e.create(t, nil)
	in := validCouponInput()
	past := couponNow.Add(-time.Minute)
	in.ExpiresAt = &past

	updated, err := e.svc.Update(ctx, c.ID, in)

	require.NoError(t, err)
	assert.Equal(t, domain.CouponStateExpired, updated.State(couponNow))
}

func TestCouponUpdateAndDeleteOfAMissingCouponAreNotFound(t *testing.T) {
	e := newCouponEnv()

	_, err := e.svc.Update(ctx, "missing", validCouponInput())
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.ErrorIs(t, e.svc.Delete(ctx, "missing"), domain.ErrNotFound)
	_, err = e.svc.Get(ctx, "missing")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestCouponListAndDelete(t *testing.T) {
	e := newCouponEnv()
	a := e.create(t, nil)
	e.create(t, func(in *usecase.CouponInput) { in.Code = "SUMMER" })

	list, err := e.svc.List(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 2)

	require.NoError(t, e.svc.Delete(ctx, a.ID))
	list, err = e.svc.List(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 1)
}

// ---------- customer: checking a code ----------

func TestValidateShowsTheDiscountAndTheNewTotal(t *testing.T) {
	e := newCouponEnv()
	e.create(t, nil) // 10 percent, minimum 500,000

	preview, err := e.svc.Validate(ctx, " spring-10 ", 2000000, "1.2.3.4")

	require.NoError(t, err)
	assert.Equal(t, "SPRING-10", preview.Code)
	assert.Equal(t, int64(2000000), preview.Subtotal)
	assert.Equal(t, int64(200000), preview.Discount)
	assert.Equal(t, int64(1800000), preview.Total)
	assert.Equal(t, 0, e.limiter.failures)
}

func TestValidateCapsAFixedDiscountAtTheSubtotal(t *testing.T) {
	e := newCouponEnv()
	e.create(t, func(in *usecase.CouponInput) { in.Type, in.Value, in.MinPurchase = domain.CouponFixed, 900000, 0 })

	preview, err := e.svc.Validate(ctx, "SPRING-10", 600000, "1.2.3.4")

	require.NoError(t, err)
	assert.Equal(t, int64(600000), preview.Discount)
	assert.Equal(t, int64(0), preview.Total)
}

func TestValidateReportsWhyACodeCannotBeUsed(t *testing.T) {
	past := couponNow.Add(-time.Hour)
	cases := []struct {
		name     string
		change   func(c *domain.Coupon)
		subtotal int64
		want     error
	}{
		{"switched off", func(c *domain.Coupon) { c.Active = false }, 1000000, domain.ErrCouponInvalid},
		{"expired", func(c *domain.Coupon) { c.ExpiresAt = &past }, 1000000, domain.ErrCouponExpired},
		{"used up", func(c *domain.Coupon) { c.UsageLimit, c.UsedCount = ptrInt(2), 2 }, 1000000, domain.ErrCouponExhausted},
		{"cart too small", func(c *domain.Coupon) {}, 100000, domain.ErrCouponMinPurchase},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newCouponEnv()
			c := e.create(t, nil)
			tc.change(e.store.byID[c.ID])

			_, err := e.svc.Validate(ctx, "SPRING-10", tc.subtotal, "1.2.3.4")

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, 0, e.limiter.failures, "a code that exists is not counted as a guess")
		})
	}
}

func TestValidateCountsCodesThatDoNotExist(t *testing.T) {
	e := newCouponEnv()

	_, err := e.svc.Validate(ctx, "NOPE", 1000000, "1.2.3.4")

	require.ErrorIs(t, err, domain.ErrCouponInvalid)
	assert.Equal(t, 1, e.limiter.failures)
}

func TestValidateStopsAnsweringAClientThatKeepsGuessing(t *testing.T) {
	e := newCouponEnv()
	e.create(t, nil)
	e.limiter.blocked = true

	_, err := e.svc.Validate(ctx, "SPRING-10", 1000000, "1.2.3.4")

	require.ErrorIs(t, err, domain.ErrTooManyAttempts)
	assert.Equal(t, 0, e.store.findByCodeCalls, "the database is not even asked")
}

func TestValidateNeedsACartWithSomethingInIt(t *testing.T) {
	e := newCouponEnv()
	e.create(t, func(in *usecase.CouponInput) { in.MinPurchase = 0 })

	_, err := e.svc.Validate(ctx, "SPRING-10", 0, "1.2.3.4")
	require.ErrorIs(t, err, domain.ErrEmptyCart)
	_, err = e.svc.Validate(ctx, "   ", 1000000, "1.2.3.4")
	require.ErrorIs(t, err, domain.ErrCouponInvalid)
}

func TestValidateStillWorksWhenTheGuessLimitCannotBeReached(t *testing.T) {
	store := newCouponStore()
	svc := usecase.NewCouponService(store, brokenLimiter{}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		WithClock(func() time.Time { return couponNow })
	c, err := svc.Create(ctx, validCouponInput())
	require.NoError(t, err)

	preview, err := svc.Validate(ctx, c.Code, 1000000, "1.2.3.4")
	require.NoError(t, err)
	assert.Equal(t, int64(100000), preview.Discount)

	_, err = svc.Validate(ctx, "NOPE", 1000000, "1.2.3.4")
	require.ErrorIs(t, err, domain.ErrCouponInvalid)
}
