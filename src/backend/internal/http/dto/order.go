package dto

import (
	"time"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

// ShippingRequest only checks sizes here. The service checks the meaning (a valid mobile number,
// a 10-digit postal code) after turning Persian digits into ASCII ones.
type ShippingRequest struct {
	Name       string `json:"name" binding:"required,max=100"`
	Phone      string `json:"phone" binding:"required,max=30"`
	City       string `json:"city" binding:"required,max=60"`
	Address    string `json:"address" binding:"required,max=300"`
	PostalCode string `json:"postalCode" binding:"required,max=20"`
}

type CreateOrderRequest struct {
	Shipping   ShippingRequest `json:"shipping"`
	CouponCode string          `json:"couponCode" binding:"omitempty,max=50"`
}

type UpdateOrderStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=pending confirmed shipped delivered cancelled"`
}

type OrderListQuery struct {
	Page     int    `form:"page" binding:"omitempty,gte=1"`
	PageSize int    `form:"pageSize" binding:"omitempty,gte=1,lte=50"`
	Status   string `form:"status" binding:"omitempty,oneof=pending confirmed shipped delivered cancelled"`
}

type AdminOrderListQuery struct {
	Page     int    `form:"page" binding:"omitempty,gte=1"`
	PageSize int    `form:"pageSize" binding:"omitempty,gte=1,lte=50"`
	Status   string `form:"status" binding:"omitempty,oneof=pending confirmed shipped delivered cancelled"`
	UserID   string `form:"userId" binding:"omitempty,uuid"`
}


type ShippingResponse struct {
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	City       string `json:"city"`
	Address    string `json:"address"`
	PostalCode string `json:"postalCode"`
}

type OrderItemResponse struct {
	ProductID   string `json:"productId"`
	VariantID   string `json:"variantId"`
	ProductName string `json:"productName"`
	Size        string `json:"size"`
	Color       string `json:"color"`
	SKU         string `json:"sku"`
	UnitPrice   int64  `json:"unitPrice"`
	Quantity    int    `json:"quantity"`
	LineTotal   int64  `json:"lineTotal"`
}

type OrderResponse struct {
	ID             string              `json:"id"`
	UserID         string              `json:"userId,omitempty"` // only in admin answers
	Status         string              `json:"status"`
	Subtotal       int64               `json:"subtotal"`
	DiscountAmount int64               `json:"discountAmount"`
	Total          int64               `json:"total"`
	CouponCode     *string             `json:"couponCode"`
	Shipping       ShippingResponse    `json:"shipping"`
	Items          []OrderItemResponse `json:"items"`
	CreatedAt      time.Time           `json:"createdAt"`
	UpdatedAt      time.Time           `json:"updatedAt"`
}

type OrderSummaryResponse struct {
	ID        string    `json:"id"`
	UserEmail string    `json:"userEmail,omitempty"` // only in admin answers
	Status    string    `json:"status"`
	Total     int64     `json:"total"`
	ItemCount int       `json:"itemCount"`
	CreatedAt time.Time `json:"createdAt"`
}


// ToOrderResponse maps an order. The user id is only shown when forAdmin is true.
func ToOrderResponse(o *domain.Order, forAdmin bool) OrderResponse {
	items := make([]OrderItemResponse, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, OrderItemResponse{
			ProductID: it.ProductID, VariantID: it.VariantID, ProductName: it.ProductName,
			Size: it.Size, Color: it.Color, SKU: it.SKU, UnitPrice: it.UnitPrice,
			Quantity: it.Quantity, LineTotal: it.LineTotal,
		})
	}
	res := OrderResponse{
		ID: o.ID, Status: string(o.Status), Subtotal: o.Subtotal, DiscountAmount: o.DiscountAmount,
		Total: o.Total, CouponCode: o.CouponCode,
		Shipping: ShippingResponse{
			Name: o.Shipping.Name, Phone: o.Shipping.Phone, City: o.Shipping.City,
			Address: o.Shipping.Address, PostalCode: o.Shipping.PostalCode,
		},
		Items: items, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
	}
	if forAdmin {
		res.UserID = o.UserID
	}
	return res
}

// ToOrderPage maps a page of orders. The customer's email is only shown when forAdmin is true.
func ToOrderPage(p *domain.OrderPage, forAdmin bool) Page[OrderSummaryResponse] {
	items := make([]OrderSummaryResponse, 0, len(p.Items))
	for _, s := range p.Items {
		item := OrderSummaryResponse{
			ID: s.ID, Status: string(s.Status), Total: s.Total, ItemCount: s.ItemCount, CreatedAt: s.CreatedAt,
		}
		if forAdmin {
			item.UserEmail = s.UserEmail
		}
		items = append(items, item)
	}
	return NewPage(items, p.Page, p.PageSize, p.Total)
}
