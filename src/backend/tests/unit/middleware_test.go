package unit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/middleware"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

func newAuthRouter(tm *usecase.TokenManager) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/me", middleware.Auth(tm), func(c *gin.Context) { c.String(http.StatusOK, middleware.UserID(c)) })
	r.GET("/admin", middleware.Auth(tm), middleware.RequireRole(domain.RoleAdmin), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	return r
}

func callWithToken(r *gin.Engine, path, header string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func tokenFor(t *testing.T, tm *usecase.TokenManager, role domain.Role) string {
	token, err := tm.NewAccessToken(&domain.User{ID: "user-1", Role: role})
	require.NoError(t, err)
	return token
}

func TestAuthRejectsMissingHeader(t *testing.T) {
	r := newAuthRouter(usecase.NewTokenManager(testSecret, time.Minute))

	rec := callWithToken(r, "/me", "")

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), `"code":"UNAUTHORIZED"`)
}

func TestAuthRejectsGarbageToken(t *testing.T) {
	r := newAuthRouter(usecase.NewTokenManager(testSecret, time.Minute))

	rec := callWithToken(r, "/me", "Bearer not.a.jwt")

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthRejectsExpiredToken(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	tm := usecase.NewTokenManager(testSecret, time.Minute).WithClock(func() time.Time { return now })
	token := tokenFor(t, tm, domain.RoleCustomer)
	now = now.Add(2 * time.Minute)

	rec := callWithToken(newAuthRouter(tm), "/me", "Bearer "+token)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthAcceptsValidTokenAndSetsUserID(t *testing.T) {
	tm := usecase.NewTokenManager(testSecret, time.Minute)

	rec := callWithToken(newAuthRouter(tm), "/me", "Bearer "+tokenFor(t, tm, domain.RoleCustomer))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "user-1", rec.Body.String())
}

func TestCustomerCannotReachAdminRoute(t *testing.T) {
	tm := usecase.NewTokenManager(testSecret, time.Minute)

	rec := callWithToken(newAuthRouter(tm), "/admin", "Bearer "+tokenFor(t, tm, domain.RoleCustomer))

	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), `"code":"FORBIDDEN"`)
}

func TestAdminCanReachAdminRoute(t *testing.T) {
	tm := usecase.NewTokenManager(testSecret, time.Minute)

	rec := callWithToken(newAuthRouter(tm), "/admin", "Bearer "+tokenFor(t, tm, domain.RoleAdmin))

	assert.Equal(t, http.StatusOK, rec.Code)
}
