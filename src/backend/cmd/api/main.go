package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PouyaOm/Elora-shop/internal/cache"
	"github.com/PouyaOm/Elora-shop/internal/config"
	"github.com/PouyaOm/Elora-shop/internal/http/handler"
	httpapi "github.com/PouyaOm/Elora-shop/internal/http"
	"github.com/PouyaOm/Elora-shop/internal/repository/postgres"
	"github.com/PouyaOm/Elora-shop/internal/usecase"
	"github.com/PouyaOm/Elora-shop/internal/http/dto"
	"github.com/PouyaOm/Elora-shop/internal/storage"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	if err := dto.RegisterValidators(); err != nil {
		return fmt.Errorf("validators: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.RunMigrations {
		if err := postgres.RunMigrations(cfg.DatabaseURL, cfg.MigrationsPath); err != nil {
			return fmt.Errorf("migrations: %w", err)
		}
		log.Info("migrations applied")
	}

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()

	rdb, err := cache.NewRedis(ctx, cfg.RedisAddr, cfg.RedisPassword)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer rdb.Close()

	uploads, err := storage.NewLocal(cfg.UploadDir)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}

	tokenManager := usecase.NewTokenManager(cfg.JWTSecret, cfg.AccessTokenTTL)
	authService := usecase.NewAuthService(
		postgres.NewUserRepository(pool),
		postgres.NewRefreshTokenRepository(pool),
		tokenManager,
		cache.NewLoginLimiter(rdb, cfg.LoginMaxAttempts, cfg.LoginWindow),
		log,
		usecase.AuthConfig{RefreshTTL: cfg.RefreshTokenTTL, BcryptCost: cfg.BcryptCost},
	)

	categoryRepo := postgres.NewCategoryRepository(pool)
	categoryService := usecase.NewCategoryService(categoryRepo)
	productService := usecase.NewProductService(
		postgres.NewProductRepository(pool),
		postgres.NewVariantRepository(pool),
		postgres.NewImageRepository(pool),
		categoryRepo,
		uploads,
		log,
	)

	storeService := usecase.NewStoreService(
		postgres.NewStoreRepository(pool),
		postgres.NewProductRepository(pool),
		postgres.NewReviewRepository(pool),
	)

	cartService := usecase.NewCartService(
		postgres.NewCartRepository(pool),
		cache.NewGuestCartStore(rdb, cfg.GuestCartTTL, usecase.MaxCartLines),
		log,
	)

	couponService := usecase.NewCouponService(
		postgres.NewCouponRepository(pool),
		cache.NewLoginLimiter(rdb, 10, 10*time.Minute),
		log,
	)

	orderService := usecase.NewOrderService(
		postgres.NewTxManager(pool),
		postgres.NewCartRepository(pool),
		postgres.NewStockRepository(pool),
		postgres.NewOrderRepository(pool),
		postgres.NewCouponRepository(pool),
	)
	
	router := httpapi.NewRouter(httpapi.Deps{
		Log: log,
		Checks: map[string]handler.PingFunc{
			"postgres": pool.Ping,
			"redis":    func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
		},
		Tokens: tokenManager,
		Auth:   handler.NewAuthHandler(authService),
		Category:  handler.NewCategoryHandler(categoryService),
		Product:   handler.NewProductHandler(productService),
		Variant:   handler.NewVariantHandler(productService),
		Image:     handler.NewImageHandler(productService, cfg.UploadMaxBytes),
		UploadDir: cfg.UploadDir,

		Store:       handler.NewStoreHandler(storeService),
		Cart:        handler.NewCartHandler(cartService),
		Order:       handler.NewOrderHandler(orderService),
		Coupon:      handler.NewCouponHandler(couponService, cartService),
		CORSOrigins: cfg.CORSAllowedOrigins,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("server started", "port", cfg.Port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}
