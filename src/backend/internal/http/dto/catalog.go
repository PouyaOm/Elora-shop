package dto

import (
	"time"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

type CategoryRequest struct {
	Name     string  `json:"name" binding:"required,min=2,max=100"`
	Slug     string  `json:"slug" binding:"required,max=100,slug"`
	ParentID *string `json:"parentId" binding:"omitempty,uuid"`
}

type ProductRequest struct {
	CategoryID  string `json:"categoryId" binding:"required,uuid"`
	Name        string `json:"name" binding:"required,min=2,max=200"`
	Description string `json:"description" binding:"max=5000"`
	BasePrice   int64  `json:"basePrice" binding:"gt=0,lte=1000000000000"`
	Status      string `json:"status" binding:"required,oneof=active hidden"`
}

type VariantRequest struct {
	Size  string `json:"size" binding:"required,max=20"`
	Color string `json:"color" binding:"required,max=40"`
	SKU   string `json:"sku" binding:"required,max=64"`
	Price *int64 `json:"price" binding:"omitempty,gt=0,lte=1000000000000"`
	Stock int    `json:"stock" binding:"gte=0,lte=100000"`
}

type ProductListQuery struct {
	Page       int    `form:"page" binding:"omitempty,gte=1"`
	PageSize   int    `form:"pageSize" binding:"omitempty,gte=1,lte=100"`
	CategoryID string `form:"categoryId" binding:"omitempty,uuid"`
	Status     string `form:"status" binding:"omitempty,oneof=active hidden"`
	Q          string `form:"q" binding:"omitempty,max=100"`
}

type CategoryResponse struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Slug     string  `json:"slug"`
	ParentID *string `json:"parentId"`
}

type VariantResponse struct {
	ID    string `json:"id"`
	Size  string `json:"size"`
	Color string `json:"color"`
	SKU   string `json:"sku"`
	Price *int64 `json:"price"`
	Stock int    `json:"stock"`
}

type ImageResponse struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	SortOrder int    `json:"sortOrder"`
}

type ProductResponse struct {
	ID          string            `json:"id"`
	CategoryID  string            `json:"categoryId"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	BasePrice   int64             `json:"basePrice"`
	Status      string            `json:"status"`
	CreatedAt   time.Time         `json:"createdAt"`
	Variants    []VariantResponse `json:"variants"`
	Images      []ImageResponse   `json:"images"`
}

type ProductSummaryResponse struct {
	ID           string    `json:"id"`
	CategoryID   string    `json:"categoryId"`
	Name         string    `json:"name"`
	BasePrice    int64     `json:"basePrice"`
	Status       string    `json:"status"`
	TotalStock   int       `json:"totalStock"`
	ThumbnailURL string    `json:"thumbnailUrl"`
	CreatedAt    time.Time `json:"createdAt"`
}

func ImageURL(path string) string {
	if path == "" {
		return ""
	}
	return "/uploads/" + path
}

func ToCategoryResponse(c *domain.Category) CategoryResponse {
	return CategoryResponse{ID: c.ID, Name: c.Name, Slug: c.Slug, ParentID: c.ParentID}
}

func ToCategoryResponses(list []domain.Category) []CategoryResponse {
	out := make([]CategoryResponse, 0, len(list))
	for i := range list {
		out = append(out, ToCategoryResponse(&list[i]))
	}
	return out
}

func ToVariantResponse(v *domain.Variant) VariantResponse {
	return VariantResponse{ID: v.ID, Size: v.Size, Color: v.Color, SKU: v.SKU, Price: v.Price, Stock: v.Stock}
}

func ToImageResponse(img *domain.ProductImage) ImageResponse {
	return ImageResponse{ID: img.ID, URL: ImageURL(img.FilePath), SortOrder: img.SortOrder}
}

func ToProductResponse(p *domain.Product) ProductResponse {
	variants := make([]VariantResponse, 0, len(p.Variants))
	for i := range p.Variants {
		variants = append(variants, ToVariantResponse(&p.Variants[i]))
	}
	images := make([]ImageResponse, 0, len(p.Images))
	for i := range p.Images {
		images = append(images, ToImageResponse(&p.Images[i]))
	}
	return ProductResponse{
		ID: p.ID, CategoryID: p.CategoryID, Name: p.Name, Description: p.Description,
		BasePrice: p.BasePrice, Status: string(p.Status), CreatedAt: p.CreatedAt,
		Variants: variants, Images: images,
	}
}

func ToProductPage(p *domain.ProductPage) Page[ProductSummaryResponse] {
	items := make([]ProductSummaryResponse, 0, len(p.Items))
	for _, s := range p.Items {
		items = append(items, ProductSummaryResponse{
			ID: s.ID, CategoryID: s.CategoryID, Name: s.Name, BasePrice: s.BasePrice,
			Status: string(s.Status), TotalStock: s.TotalStock, ThumbnailURL: ImageURL(s.Thumbnail),
			CreatedAt: s.CreatedAt,
		})
	}
	return NewPage(items, p.Page, p.PageSize, p.Total)
}
