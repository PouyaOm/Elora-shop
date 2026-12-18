package domain

import "time"

// DailySales is the number of orders and the revenue of one day.
type DailySales struct {
	Day     time.Time
	Orders  int
	Revenue int64
}

// TopProduct is a best-selling product in a period.
type TopProduct struct {
	ProductID string
	Name      string
	Quantity  int64
	Revenue   int64
}

// LowStockItem is a variant that is almost sold out.
type LowStockItem struct {
	VariantID   string
	ProductID   string
	ProductName string
	Size        string
	Color       string
	SKU         string
	Stock       int
}
