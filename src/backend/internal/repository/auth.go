package repository

import (
	"context"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// UserRepository stores user accounts.
type UserRepository interface {
	// Create inserts the user and fills ID and CreatedAt. Returns domain.ErrEmailTaken on a duplicate email.
	Create(ctx context.Context, u *domain.User) error
	// FindByEmail expects an already lowercased email. Returns domain.ErrNotFound if missing.
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	FindByID(ctx context.Context, id string) (*domain.User, error)
	ExistsAdmin(ctx context.Context) (bool, error)
}

// RefreshTokenRepository stores hashed refresh tokens.
type RefreshTokenRepository interface {
	Create(ctx context.Context, t *domain.RefreshToken) error
	// FindByHash returns domain.ErrNotFound if missing.
	FindByHash(ctx context.Context, hash string) (*domain.RefreshToken, error)
	// Revoke marks one token revoked. It returns false if it was already revoked.
	Revoke(ctx context.Context, id string) (bool, error)
	RevokeAllForUser(ctx context.Context, userID string) error
}
