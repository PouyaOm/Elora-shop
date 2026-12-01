package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/http/handler"
	"github.com/PouyaOm/Elora-shop/internal/http/middleware"
	"github.com/PouyaOm/Elora-shop/internal/http/response"
)

// NewRouter builds the Gin engine with all routes.
func NewRouter(log *slog.Logger, checks map[string]handler.PingFunc) *gin.Engine {
	r := gin.New()
	r.Use(middleware.Recovery(log), middleware.RequestLogger(log))

	v1 := r.Group("/api/v1")
	v1.GET("/health", handler.Health(checks))

	r.NoRoute(func(c *gin.Context) {
		response.Fail(c, http.StatusNotFound, "NOT_FOUND", "مسیر مورد نظر پیدا نشد")
	})
	return r
}
