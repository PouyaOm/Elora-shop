package repository

import (
	"context"
	"time"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// ReportRepository answers the admin reporting questions. Cancelled orders are not counted.
type ReportRepository interface {
	// SalesByDay groups orders created in [from, to) by calendar day in the given time zone.
	SalesByDay(ctx context.Context, from, to time.Time, timeZone string) ([]domain.DailySales, error)
	TopProducts(ctx context.Context, from, to time.Time, limit int) ([]domain.TopProduct, error)
	LowStock(ctx context.Context, threshold, limit int) ([]domain.LowStockItem, error)
}
