package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/http/handler"
	"github.com/PouyaOm/Elora-shop/internal/http/middleware"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
	"github.com/PouyaOm/Elora-shop/internal/domain"
)

type Deps struct {
	Log    *slog.Logger
	Checks map[string]handler.PingFunc
	Tokens *usecase.TokenManager
	Auth   *handler.AuthHandler
}

// NewRouter builds the Gin engine with all routes.
func NewRouter(d Deps) *gin.Engine {
	r := gin.New()

	_ = r.SetTrustedProxies(nil)
	r.Use(middleware.Recovery(d.Log), middleware.RequestLogger(d.Log))

	v1 := r.Group("/api/v1")
	v1.GET("/health", handler.Health(d.Checks))

	auth := v1.Group("/auth")
	auth.POST("/register", d.Auth.Register)
	auth.POST("/login", d.Auth.Login)
	auth.POST("/refresh", d.Auth.Refresh)
	auth.POST("/logout", d.Auth.Logout)

	authed := v1.Group("", middleware.Auth(d.Tokens))
	authed.GET("/me", d.Auth.Me)

	//temp
	admin := v1.Group("/admin", middleware.Auth(d.Tokens), middleware.RequireRole(domain.RoleAdmin))
	admin.GET("/ping", func(c *gin.Context) {
		response.OK(c, http.StatusOK, gin.H{"message": "admin ok"})
	})

	r.NoRoute(func(c *gin.Context) {
		response.Fail(c, http.StatusNotFound, "NOT_FOUND", "مسیر مورد نظر پیدا نشد")
	})
	return r
}
