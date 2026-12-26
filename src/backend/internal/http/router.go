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
	Log       *slog.Logger
	Checks    map[string]handler.PingFunc
	Tokens 	  *usecase.TokenManager
	Auth      *handler.AuthHandler
	Category  *handler.CategoryHandler
	Product   *handler.ProductHandler
	Variant   *handler.VariantHandler
	Image     *handler.ImageHandler
	UploadDir string

	Store       *handler.StoreHandler
	Cart        *handler.CartHandler
	Order       *handler.OrderHandler
	Coupon      *handler.CouponHandler
	CORSOrigins []string
}

// NewRouter builds the Gin engine with all routes.
func NewRouter(d Deps) *gin.Engine {
	r := gin.New()

	_ = r.SetTrustedProxies(nil)
	r.Use(middleware.Recovery(d.Log), middleware.RequestLogger(d.Log), middleware.SecurityHeaders(), middleware.CORS(d.CORSOrigins))

	r.Static("/uploads", d.UploadDir)

	v1 := r.Group("/api/v1")
	v1.GET("/health", handler.Health(d.Checks))
	v1.GET("/categories", d.Category.List)

	v1.GET("/products", d.Store.List)
	v1.GET("/products/:id", d.Store.Detail)
	v1.GET("/products/:id/reviews", d.Store.Reviews)
	v1.GET("/catalog/filters", d.Store.Facets)

	cart := v1.Group("/cart", middleware.OptionalAuth(d.Tokens))
	cart.GET("", d.Cart.Get)
	cart.DELETE("", d.Cart.Clear)
	cart.POST("/items", d.Cart.AddItem)
	cart.PATCH("/items/:variantId", d.Cart.SetQuantity)
	cart.DELETE("/items/:variantId", d.Cart.RemoveItem)
	v1.POST("/cart/merge", middleware.Auth(d.Tokens), d.Cart.Merge)

	v1.POST("/coupons/validate", middleware.OptionalAuth(d.Tokens), d.Coupon.Validate)

	auth := v1.Group("/auth")
	auth.POST("/register", d.Auth.Register)
	auth.POST("/login", d.Auth.Login)
	auth.POST("/refresh", d.Auth.Refresh)
	auth.POST("/logout", d.Auth.Logout)

	authed := v1.Group("", middleware.Auth(d.Tokens))
	authed.GET("/me", d.Auth.Me)
	authed.POST("/orders", d.Order.Create)
	authed.GET("/orders", d.Order.List)
	authed.GET("/orders/:id", d.Order.Get)
	authed.POST("/orders/:id/cancel", d.Order.Cancel)

	admin := v1.Group("/admin", middleware.Auth(d.Tokens), middleware.RequireRole(domain.RoleAdmin))

	admin.GET("/categories", d.Category.List)
	admin.POST("/categories", d.Category.Create)
	admin.GET("/categories/:id", d.Category.Get)
	admin.PUT("/categories/:id", d.Category.Update)
	admin.DELETE("/categories/:id", d.Category.Delete)

	admin.GET("/products", d.Product.List)
	admin.POST("/products", d.Product.Create)
	admin.GET("/products/:id", d.Product.Get)
	admin.PUT("/products/:id", d.Product.Update)
	admin.DELETE("/products/:id", d.Product.Delete)

	admin.POST("/products/:id/variants", d.Variant.Create)
	admin.PUT("/products/:id/variants/:variantId", d.Variant.Update)
	admin.DELETE("/products/:id/variants/:variantId", d.Variant.Delete)

	admin.POST("/products/:id/images", d.Image.Upload)
	admin.DELETE("/products/:id/images/:imageId", d.Image.Delete)

	admin.GET("/orders", d.Order.AdminList)
	admin.GET("/orders/:id", d.Order.AdminGet)
	admin.PATCH("/orders/:id/status", d.Order.AdminUpdateStatus)

	admin.GET("/coupons", d.Coupon.List)
	admin.POST("/coupons", d.Coupon.Create)
	admin.GET("/coupons/:id", d.Coupon.Get)
	admin.PUT("/coupons/:id", d.Coupon.Update)
	admin.DELETE("/coupons/:id", d.Coupon.Delete)

	r.NoRoute(func(c *gin.Context) {
		response.Fail(c, http.StatusNotFound, "NOT_FOUND", "مسیر مورد نظر پیدا نشد")
	})
	return r
}
