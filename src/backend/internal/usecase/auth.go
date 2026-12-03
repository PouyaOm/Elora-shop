package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/repository"
)

type AuthConfig struct {
	RefreshTTL time.Duration
	BcryptCost int
	Now func() time.Time
}

type AuthService struct {
	users     repository.UserRepository
	tokens    repository.RefreshTokenRepository
	jwt       *TokenManager
	limiter   LoginLimiter
	log       *slog.Logger
	cfg       AuthConfig
	now       func() time.Time
	dummyHash []byte
}

func NewAuthService(
	users repository.UserRepository,
	tokens repository.RefreshTokenRepository,
	jwt *TokenManager,
	limiter LoginLimiter,
	log *slog.Logger,
	cfg AuthConfig,
) *AuthService {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	// Used to spend the same time on unknown emails as on real ones.
	dummy, _ := bcrypt.GenerateFromPassword([]byte("not-a-real-password"), cfg.BcryptCost)
	return &AuthService{
		users: users, tokens: tokens, jwt: jwt, limiter: limiter,
		log: log, cfg: cfg, now: now, dummyHash: dummy,
	}
}

type RegisterInput struct {
	Email    string
	Password string
	FullName string
}

type LoginInput struct {
	Email    string
	Password string
	IP       string
}

type AuthResult struct {
	User         *domain.User
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (s *AuthService) Register(ctx context.Context, in RegisterInput) (*AuthResult, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), s.cfg.BcryptCost)
	if err != nil {
		return nil, err
	}
	u := &domain.User{
		Email:        normalizeEmail(in.Email),
		PasswordHash: string(hash),
		FullName:     strings.TrimSpace(in.FullName),
		Role:         domain.RoleCustomer,
	}
	if err := s.users.Create(ctx, u); err != nil {
		return nil, err
	}
	return s.issueTokens(ctx, u)
}

func (s *AuthService) Login(ctx context.Context, in LoginInput) (*AuthResult, error) {
	email := normalizeEmail(in.Email)
	key := "login:" + in.IP + "|" + email

	blocked, err := s.limiter.Blocked(ctx, key)
	if err != nil {
		// If Redis is down we still allow logins.
		s.log.Warn("login limiter unavailable", "error", err)
	} else if blocked {
		return nil, domain.ErrTooManyAttempts
	}

	user, err := s.users.FindByEmail(ctx, email)
	found := err == nil
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	hash := s.dummyHash
	if found {
		hash = []byte(user.PasswordHash)
	}
	compareErr := bcrypt.CompareHashAndPassword(hash, []byte(in.Password))

	if !found || compareErr != nil {
		if err := s.limiter.RecordFailure(ctx, key); err != nil {
			s.log.Warn("login limiter unavailable", "error", err)
		}
		return nil, domain.ErrInvalidCredentials
	}

	if err := s.limiter.Reset(ctx, key); err != nil {
		s.log.Warn("login limiter unavailable", "error", err)
	}
	return s.issueTokens(ctx, user)
}

// Refresh swaps a valid refresh token for a new pair. The old token becomes unusable.
// If an already used token shows up again, every session of that user is revoked.
func (s *AuthService) Refresh(ctx context.Context, rawToken string) (*AuthResult, error) {
	stored, err := s.tokens.FindByHash(ctx, hashToken(rawToken))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrTokenInvalid
	}
	if err != nil {
		return nil, err
	}

	if stored.RevokedAt != nil {
		if err := s.tokens.RevokeAllForUser(ctx, stored.UserID); err != nil {
			return nil, err
		}
		return nil, domain.ErrTokenInvalid
	}
	if !s.now().Before(stored.ExpiresAt) {
		return nil, domain.ErrTokenInvalid
	}

	revoked, err := s.tokens.Revoke(ctx, stored.ID)
	if err != nil {
		return nil, err
	}
	if !revoked {
		// Another request used the same token at the same moment.
		if err := s.tokens.RevokeAllForUser(ctx, stored.UserID); err != nil {
			return nil, err
		}
		return nil, domain.ErrTokenInvalid
	}

	user, err := s.users.FindByID(ctx, stored.UserID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrTokenInvalid
	}
	if err != nil {
		return nil, err
	}
	return s.issueTokens(ctx, user)
}

// Logout revokes the given refresh token. Unknown tokens are ignored.
func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	stored, err := s.tokens.FindByHash(ctx, hashToken(rawToken))
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.tokens.Revoke(ctx, stored.ID)
	return err
}

func (s *AuthService) Me(ctx context.Context, userID string) (*domain.User, error) {
	return s.users.FindByID(ctx, userID)
}

// EnsureAdmin creates the first admin account if no admin exists yet.
func (s *AuthService) EnsureAdmin(ctx context.Context, email, password, fullName string) (bool, error) {
	exists, err := s.users.ExistsAdmin(ctx)
	if err != nil || exists {
		return false, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cfg.BcryptCost)
	if err != nil {
		return false, err
	}
	u := &domain.User{
		Email:        normalizeEmail(email),
		PasswordHash: string(hash),
		FullName:     fullName,
		Role:         domain.RoleAdmin,
	}
	if err := s.users.Create(ctx, u); err != nil {
		return false, err
	}
	return true, nil
}

func (s *AuthService) issueTokens(ctx context.Context, u *domain.User) (*AuthResult, error) {
	access, err := s.jwt.NewAccessToken(u)
	if err != nil {
		return nil, err
	}
	raw, hash, err := newRefreshToken()
	if err != nil {
		return nil, err
	}
	rt := &domain.RefreshToken{
		UserID:    u.ID,
		TokenHash: hash,
		ExpiresAt: s.now().Add(s.cfg.RefreshTTL),
	}
	if err := s.tokens.Create(ctx, rt); err != nil {
		return nil, err
	}
	return &AuthResult{
		User:         u,
		AccessToken:  access,
		RefreshToken: raw,
		ExpiresIn:    int64(s.jwt.TTL().Seconds()),
	}, nil
}

func newRefreshToken() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
