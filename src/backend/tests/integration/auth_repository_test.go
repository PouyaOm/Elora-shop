package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository/postgres"
)

func newUser(email string, role domain.Role) *domain.User {
	return &domain.User{Email: email, PasswordHash: "hash", FullName: "Sara Ahmadi", Role: role}
}

func TestUserCreateAndFind(t *testing.T) {
	ctx := context.Background()
	repo := postgres.NewUserRepository(testPool(t))
	u := newUser("sara@example.com", domain.RoleCustomer)

	require.NoError(t, repo.Create(ctx, u))
	assert.NotEmpty(t, u.ID)

	byEmail, err := repo.FindByEmail(ctx, "sara@example.com")
	require.NoError(t, err)
	assert.Equal(t, u.ID, byEmail.ID)
	assert.Equal(t, domain.RoleCustomer, byEmail.Role)

	byID, err := repo.FindByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "sara@example.com", byID.Email)

	_, err = repo.FindByEmail(ctx, "nobody@example.com")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestUserEmailMustBeUniqueIgnoringCase(t *testing.T) {
	ctx := context.Background()
	repo := postgres.NewUserRepository(testPool(t))
	require.NoError(t, repo.Create(ctx, newUser("sara@example.com", domain.RoleCustomer)))

	err := repo.Create(ctx, newUser("SARA@example.com", domain.RoleCustomer))

	require.ErrorIs(t, err, domain.ErrEmailTaken)
}

func TestExistsAdmin(t *testing.T) {
	ctx := context.Background()
	repo := postgres.NewUserRepository(testPool(t))

	exists, err := repo.ExistsAdmin(ctx)
	require.NoError(t, err)
	assert.False(t, exists)

	require.NoError(t, repo.Create(ctx, newUser("admin@example.com", domain.RoleAdmin)))

	exists, err = repo.ExistsAdmin(ctx)
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestRefreshTokenRevokeWorksOnlyOnce(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	users := postgres.NewUserRepository(pool)
	tokens := postgres.NewRefreshTokenRepository(pool)
	u := newUser("sara@example.com", domain.RoleCustomer)
	require.NoError(t, users.Create(ctx, u))

	rt := &domain.RefreshToken{UserID: u.ID, TokenHash: "hash-1", ExpiresAt: time.Now().Add(time.Hour)}
	require.NoError(t, tokens.Create(ctx, rt))

	found, err := tokens.FindByHash(ctx, "hash-1")
	require.NoError(t, err)
	assert.Nil(t, found.RevokedAt)

	revoked, err := tokens.Revoke(ctx, rt.ID)
	require.NoError(t, err)
	assert.True(t, revoked)

	revoked, err = tokens.Revoke(ctx, rt.ID)
	require.NoError(t, err)
	assert.False(t, revoked)

	found, err = tokens.FindByHash(ctx, "hash-1")
	require.NoError(t, err)
	assert.NotNil(t, found.RevokedAt)

	_, err = tokens.FindByHash(ctx, "unknown")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRevokeAllForUser(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	users := postgres.NewUserRepository(pool)
	tokens := postgres.NewRefreshTokenRepository(pool)
	u := newUser("sara@example.com", domain.RoleCustomer)
	require.NoError(t, users.Create(ctx, u))
	for _, h := range []string{"a", "b"} {
		require.NoError(t, tokens.Create(ctx, &domain.RefreshToken{
			UserID: u.ID, TokenHash: h, ExpiresAt: time.Now().Add(time.Hour),
		}))
	}

	require.NoError(t, tokens.RevokeAllForUser(ctx, u.ID))

	for _, h := range []string{"a", "b"} {
		found, err := tokens.FindByHash(ctx, h)
		require.NoError(t, err)
		assert.NotNil(t, found.RevokedAt, h)
	}
}
