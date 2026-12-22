package dto

import "github.com/PouyaOm/Elora-shop/internal/usecase"

type AddCartItemRequest struct {
	VariantID string `json:"variantId" binding:"required,uuid"`
	Quantity  int    `json:"quantity" binding:"gte=1,lte=100"`
}

type SetCartQuantityRequest struct {
	Quantity int `json:"quantity" binding:"gte=1,lte=100"`
}

type CartItemResponse struct {
	VariantID    string `json:"variantId"`
	ProductID    string `json:"productId"`
	ProductName  string `json:"productName"`
	Size         string `json:"size"`
	Color        string `json:"color"`
	UnitPrice    int64  `json:"unitPrice"`
	Quantity     int    `json:"quantity"`
	LineTotal    int64  `json:"lineTotal"`
	Stock        int    `json:"stock"`
	Available bool `json:"available"`
	InStock      bool   `json:"inStock"`
	ThumbnailURL string `json:"thumbnailUrl"`
}

type CartResponse struct {
	// CartToken is only present for guests. Keep it and send it back in the X-Cart-Token header.
	CartToken string             `json:"cartToken,omitempty"`
	Items     []CartItemResponse `json:"items"`
	Subtotal  int64              `json:"subtotal"`
	ItemCount int                `json:"itemCount"`
}

func ToCartResponse(v *usecase.CartView) CartResponse {
	items := make([]CartItemResponse, 0, len(v.Cart.Items))
	for _, it := range v.Cart.Items {
		items = append(items, CartItemResponse{
			VariantID: it.VariantID, ProductID: it.ProductID, ProductName: it.ProductName,
			Size: it.Size, Color: it.Color, UnitPrice: it.UnitPrice, Quantity: it.Quantity,
			LineTotal: it.LineTotal(), Stock: it.Stock, Available: it.Available,
			InStock:      it.Available && it.Stock >= it.Quantity,
			ThumbnailURL: ImageURL(it.Thumbnail),
		})
	}
	return CartResponse{
		CartToken: v.GuestToken,
		Items:     items,
		Subtotal:  v.Cart.Subtotal(),
		ItemCount: v.Cart.ItemCount(),
	}
}
