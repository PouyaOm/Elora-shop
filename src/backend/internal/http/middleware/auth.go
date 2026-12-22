package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/domain"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
)

const (
	ctxUserID = "userID"
	ctxRole   = "role"
)

func Auth(tokens *usecase.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		scheme, token, ok := strings.Cut(c.GetHeader("Authorization"), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
			response.Error(c, domain.ErrUnauthorized)
			return
		}
		claims, err := tokens.ParseAccessToken(token)
		if err != nil {
			response.Error(c, domain.ErrUnauthorized)
			return
		}
		c.Set(ctxUserID, claims.Subject)
		c.Set(ctxRole, claims.Role)
		c.Next()
	}
}

func RequireRole(role domain.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		if got, _ := c.Get(ctxRole); got != string(role) {
			response.Error(c, domain.ErrForbidden)
			return
		}
		c.Next()
	}
}

func UserID(c *gin.Context) string {
	id, _ := c.Get(ctxUserID)
	s, _ := id.(string)
	return s
}

func OptionalAuth(tokens *usecase.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			c.Next()
			return
		}
		scheme, token, ok := strings.Cut(header, " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
			response.Error(c, domain.ErrUnauthorized)
			return
		}
		claims, err := tokens.ParseAccessToken(token)
		if err != nil {
			response.Error(c, domain.ErrUnauthorized)
			return
		}
		c.Set(ctxUserID, claims.Subject)
		c.Set(ctxRole, claims.Role)
		c.Next()
	}
}
