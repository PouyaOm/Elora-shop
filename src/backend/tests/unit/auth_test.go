package unit

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

// ---------- in-memory fakes ----------

type memUsers struct {
	byEmail map[string]*domain.User
	byID    map[string]*domain.User
	n       int
}

func newMemUsers() *memUsers {
	return &memUsers{byEmail: map[string]*domain.User{}, byID: map[string]*domain.User{}}
}

func (m *memUsers) Create(_ context.Context, u *domain.User) error {
	if _, ok := m.byEmail[u.Email]; ok {
		return domain.ErrEmailTaken
	}
	m.n++
	u.ID = fmt.Sprintf("user-%d", m.n)
	u.CreatedAt = time.Now()
	stored := *u
	m.byEmail[u.Email] = &stored
	m.byID[u.ID] = &stored
	return nil
}

func (m *memUsers) FindByEmail(_ context.Context, email string) (*domain.User, error) {
	u, ok := m.byEmail[email]
	if !ok {
		return nil, domain.ErrNotFound
	}
	c := *u
	return &c, nil
}

func (m *memUsers) FindByID(_ context.Context, id string) (*domain.User, error) {
	u, ok := m.byID[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	c := *u
	return &c, nil
}

func (m *memUsers) ExistsAdmin(context.Context) (bool, error) {
	for _, u := range m.byID {
		if u.Role == domain.RoleAdmin {
			return true, nil
		}
	}
	return false, nil
}

type memTokens struct {
	byHash map[string]*domain.RefreshToken
	n      int
	clock  func() time.Time
}

func (m *memTokens) Create(_ context.Context, t *domain.RefreshToken) error {
	m.n++
	t.ID = fmt.Sprintf("rt-%d", m.n)
	stored := *t
	m.byHash[t.TokenHash] = &stored
	return nil
}

func (m *memTokens) FindByHash(_ context.Context, hash string) (*domain.RefreshToken, error) {
	t, ok := m.byHash[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	c := *t
	return &c, nil
}

func (m *memTokens) Revoke(_ context.Context, id string) (bool, error) {
	for _, t := range m.byHash {
		if t.ID == id {
			if t.RevokedAt != nil {
				return false, nil
			}
			now := m.clock()
			t.RevokedAt = &now
			return true, nil
		}
	}
	return false, nil
}

func (m *memTokens) RevokeAllForUser(_ context.Context, userID string) error {
	now := m.clock()
	for _, t := range m.byHash {
		if t.UserID == userID && t.RevokedAt == nil {
			t.RevokedAt = &now
		}
	}
	return nil
}

type fakeLimiter struct {
	blocked  bool
	failures int
	resets   int
}

func (f *fakeLimiter) Blocked(context.Context, string) (bool, error) { return f.blocked, nil }
func (f *fakeLimiter) RecordFailure(context.Context, string) error   { f.failures++; return nil }
func (f *fakeLimiter) Reset(context.Context, string) error           { f.resets++; return nil }

// ---------- test environment ----------

type authEnv struct {
	svc     *usecase.AuthService
	tm      *usecase.TokenManager
	users   *memUsers
	tokens  *memTokens
	limiter *fakeLimiter
	now     time.Time
}

func newAuthEnv() *authEnv {
	e := &authEnv{
		users:   newMemUsers(),
		limiter: &fakeLimiter{},
		now:     time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
	}
	clock := func() time.Time { return e.now }
	e.tokens = &memTokens{byHash: map[string]*domain.RefreshToken{}, clock: clock}
	e.tm = usecase.NewTokenManager(testSecret, 15*time.Minute).WithClock(clock)
	e.svc = usecase.NewAuthService(
		e.users, e.tokens, e.tm, e.limiter,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		usecase.AuthConfig{RefreshTTL: 24 * time.Hour, BcryptCost: bcrypt.MinCost, Now: clock},
	)
	return e
}

func (e *authEnv) register(t *testing.T, email string) *usecase.AuthResult {
	res, err := e.svc.Register(context.Background(), usecase.RegisterInput{
		Email: email, Password: "password123", FullName: "Sara Ahmadi",
	})
	require.NoError(t, err)
	return res
}

// ---------- tests ----------

func TestRegisterCreatesCustomerWithTokens(t *testing.T) {
	e := newAuthEnv()

	res := e.register(t, "  Sara@Example.com ")

	assert.Equal(t, "sara@example.com", res.User.Email)
	assert.Equal(t, domain.RoleCustomer, res.User.Role)
	assert.NotEmpty(t, res.AccessToken)
	assert.NotEmpty(t, res.RefreshToken)
	assert.Equal(t, int64(900), res.ExpiresIn)
	assert.NotEqual(t, "password123", res.User.PasswordHash)
}

func TestRegisterRejectsDuplicateEmail(t *testing.T) {
	e := newAuthEnv()
	e.register(t, "sara@example.com")

	_, err := e.svc.Register(context.Background(), usecase.RegisterInput{
		Email: "sara@example.com", Password: "password123", FullName: "Other",
	})

	require.ErrorIs(t, err, domain.ErrEmailTaken)
}

func TestLoginSuccessResetsLimiter(t *testing.T) {
	e := newAuthEnv()
	e.register(t, "sara@example.com")

	res, err := e.svc.Login(context.Background(), usecase.LoginInput{
		Email: "SARA@example.com", Password: "password123", IP: "1.2.3.4",
	})

	require.NoError(t, err)
	assert.NotEmpty(t, res.AccessToken)
	assert.Equal(t, 1, e.limiter.resets)
}

func TestLoginWrongPasswordIsRecorded(t *testing.T) {
	e := newAuthEnv()
	e.register(t, "sara@example.com")

	_, err := e.svc.Login(context.Background(), usecase.LoginInput{
		Email: "sara@example.com", Password: "wrong-password", IP: "1.2.3.4",
	})

	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	assert.Equal(t, 1, e.limiter.failures)
}

func TestLoginUnknownEmailGivesSameError(t *testing.T) {
	e := newAuthEnv()

	_, err := e.svc.Login(context.Background(), usecase.LoginInput{
		Email: "nobody@example.com", Password: "password123", IP: "1.2.3.4",
	})

	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	assert.Equal(t, 1, e.limiter.failures)
}

func TestLoginBlockedWhenLimiterSaysSo(t *testing.T) {
	e := newAuthEnv()
	e.register(t, "sara@example.com")
	e.limiter.blocked = true

	_, err := e.svc.Login(context.Background(), usecase.LoginInput{
		Email: "sara@example.com", Password: "password123", IP: "1.2.3.4",
	})

	require.ErrorIs(t, err, domain.ErrTooManyAttempts)
}

func TestAccessTokenContainsUserAndRole(t *testing.T) {
	e := newAuthEnv()
	res := e.register(t, "sara@example.com")

	claims, err := e.tm.ParseAccessToken(res.AccessToken)

	require.NoError(t, err)
	assert.Equal(t, res.User.ID, claims.Subject)
	assert.Equal(t, "customer", claims.Role)
}

func TestAccessTokenExpires(t *testing.T) {
	e := newAuthEnv()
	res := e.register(t, "sara@example.com")

	e.now = e.now.Add(16 * time.Minute)
	_, err := e.tm.ParseAccessToken(res.AccessToken)

	require.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestTamperedAccessTokenIsRejected(t *testing.T) {
	e := newAuthEnv()
	res := e.register(t, "sara@example.com")

	_, err := e.tm.ParseAccessToken(res.AccessToken + "x")

	require.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestRefreshRotatesToken(t *testing.T) {
	e := newAuthEnv()
	first := e.register(t, "sara@example.com")

	second, err := e.svc.Refresh(context.Background(), first.RefreshToken)

	require.NoError(t, err)
	assert.NotEqual(t, first.RefreshToken, second.RefreshToken)
	assert.NotEmpty(t, second.AccessToken)
}

func TestReusedRefreshTokenRevokesAllSessions(t *testing.T) {
	e := newAuthEnv()
	first := e.register(t, "sara@example.com")
	second, err := e.svc.Refresh(context.Background(), first.RefreshToken)
	require.NoError(t, err)

	// The old token is used a second time.
	_, err = e.svc.Refresh(context.Background(), first.RefreshToken)
	require.ErrorIs(t, err, domain.ErrTokenInvalid)

	// The newer token was revoked as a safety measure.
	_, err = e.svc.Refresh(context.Background(), second.RefreshToken)
	require.ErrorIs(t, err, domain.ErrTokenInvalid)
}

func TestExpiredRefreshTokenIsRejected(t *testing.T) {
	e := newAuthEnv()
	res := e.register(t, "sara@example.com")

	e.now = e.now.Add(48 * time.Hour)
	_, err := e.svc.Refresh(context.Background(), res.RefreshToken)

	require.ErrorIs(t, err, domain.ErrTokenInvalid)
}

func TestUnknownRefreshTokenIsRejected(t *testing.T) {
	e := newAuthEnv()

	_, err := e.svc.Refresh(context.Background(), "not-a-token")

	require.ErrorIs(t, err, domain.ErrTokenInvalid)
}

func TestLogoutRevokesRefreshToken(t *testing.T) {
	e := newAuthEnv()
	res := e.register(t, "sara@example.com")

	require.NoError(t, e.svc.Logout(context.Background(), res.RefreshToken))
	_, err := e.svc.Refresh(context.Background(), res.RefreshToken)

	require.ErrorIs(t, err, domain.ErrTokenInvalid)
}

func TestLogoutWithUnknownTokenIsIgnored(t *testing.T) {
	e := newAuthEnv()

	require.NoError(t, e.svc.Logout(context.Background(), "not-a-token"))
}

/*func TestEnsureAdminCreatesOnlyOnce(t *testing.T) {
	e := newAuthEnv()

	created, err := e.svc.EnsureAdmin(context.Background(), "admin@example.com", "admin-password", "Admin")
	require.NoError(t, err)
	assert.True(t, created)

	created, err = e.svc.EnsureAdmin(context.Background(), "other@example.com", "admin-password", "Admin")
	require.NoError(t, err)
	assert.False(t, created)

	admins := 0
	for _, u := range e.users.byID {
		if u.Role == domain.RoleAdmin {
			admins++
		}
	}
	assert.Equal(t, 1, admins)
}*/
