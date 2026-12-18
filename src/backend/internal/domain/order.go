package domain

import "time"

type OrderStatus string

const (
	OrderPending   OrderStatus = "pending"
	OrderConfirmed OrderStatus = "confirmed"
	OrderShipped   OrderStatus = "shipped"
	OrderDelivered OrderStatus = "delivered"
	OrderCancelled OrderStatus = "cancelled"
)

var allowedTransitions = map[OrderStatus][]OrderStatus{
	OrderPending:   {OrderConfirmed, OrderCancelled},
	OrderConfirmed: {OrderShipped, OrderCancelled},
	OrderShipped:   {OrderDelivered},
}

// Valid reports whether s is one of the known statuses.
func (s OrderStatus) Valid() bool {
	switch s {
	case OrderPending, OrderConfirmed, OrderShipped, OrderDelivered, OrderCancelled:
		return true
	}
	return false
}

// CanTransition reports whether an order may move from one status to another.
func CanTransition(from, to OrderStatus) bool {
	for _, next := range allowedTransitions[from] {
		if next == to {
			return true
		}
	}
	return false
}

// ShippingAddress is copied into the order, so later profile changes do not alter it.
type ShippingAddress struct {
	Name       string
	Phone      string
	City       string
	Address    string
	PostalCode string
}

// OrderItem is a purchased line. Product data is a snapshot taken at purchase time.
type OrderItem struct {
	ID          string
	OrderID     string
	ProductID   string
	VariantID   string
	ProductName string
	Size        string
	Color       string
	SKU         string
	UnitPrice   int64
	Quantity    int
	LineTotal   int64
}

// Order is a placed purchase.
type Order struct {
	ID             string
	UserID         string
	CouponID       *string
	CouponCode     *string
	Status         OrderStatus
	Subtotal       int64
	DiscountAmount int64
	Total          int64
	Shipping       ShippingAddress
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Items          []OrderItem
}

// OrderSummary is the short form used in lists.
type OrderSummary struct {
	ID        string
	UserID    string
	UserEmail string
	Status    OrderStatus
	Total     int64
	ItemCount int
	CreatedAt time.Time
}

// OrderFilter describes one page of an order list. Empty fields mean "any".
type OrderFilter struct {
	Page     int
	PageSize int
	UserID   string
	Status   string
}

func (f OrderFilter) Offset() int { return (f.Page - 1) * f.PageSize }

// OrderPage is one page of order summaries.
type OrderPage struct {
	Items    []OrderSummary
	Page     int
	PageSize int
	Total    int
}

// OrderableVariant is a variant read for an order: its price, stock and snapshot data.
type OrderableVariant struct {
	VariantID   string
	ProductID   string
	ProductName string
	Size        string
	Color       string
	SKU         string
	UnitPrice   int64
	Stock       int
	Available   bool
}
