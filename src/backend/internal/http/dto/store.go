package dto

import (
	"strings"
	"time"

	"github.com/PouyaOm/Elora-shop/internal/domain"
)

type StoreListQuery struct {
	Page       int    `form:"page" binding:"omitempty,gte=1"`
	PageSize   int    `form:"pageSize" binding:"omitempty,gte=1,lte=60"`
	CategoryID string `form:"categoryId" binding:"omitempty,uuid"`
	Size       string `form:"size" binding:"omitempty,max=20"`
	Color      string `form:"color" binding:"omitempty,max=40"`
	MinPrice   *int64 `form:"minPrice" binding:"omitempty,gte=0"`
	MaxPrice   *int64 `form:"maxPrice" binding:"omitempty,gte=0"`
	InStock    bool   `form:"inStock"`
	Q          string `form:"q" binding:"omitempty,max=100"`
	Sort       string `form:"sort" binding:"omitempty,oneof=newest price_asc price_desc rating"`
}

type ReviewListQuery struct {
	Page     int `form:"page" binding:"omitempty,gte=1"`
	PageSize int `form:"pageSize" binding:"omitempty,gte=1,lte=50"`
}

type FacetsQuery struct {
	CategoryID string `form:"categoryId" binding:"omitempty,uuid"`
}

type StoreProductResponse struct {
	ID           string    `json:"id"`
	CategoryID   string    `json:"categoryId"`
	Name         string    `json:"name"`
	MinPrice     int64     `json:"minPrice"`
	MaxPrice     int64     `json:"maxPrice"`
	InStock      bool      `json:"inStock"`
	ThumbnailURL string    `json:"thumbnailUrl"`
	Rating       float64   `json:"rating"`
	ReviewCount  int       `json:"reviewCount"`
	CreatedAt    time.Time `json:"createdAt"`
}

type StoreVariantResponse struct {
	ID      string `json:"id"`
	Size    string `json:"size"`
	Color   string `json:"color"`
	Price   int64  `json:"price"`
	Stock   int    `json:"stock"`
	InStock bool   `json:"inStock"`
}

type RatingResponse struct {
	Average float64 `json:"average"`
	Count   int     `json:"count"`
}

type StoreProductDetailResponse struct {
	ID          string                 `json:"id"`
	CategoryID  string                 `json:"categoryId"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	MinPrice    int64                  `json:"minPrice"`
	MaxPrice    int64                  `json:"maxPrice"`
	InStock     bool                   `json:"inStock"`
	Variants    []StoreVariantResponse `json:"variants"`
	Images      []ImageResponse        `json:"images"`
	Rating      RatingResponse         `json:"rating"`
}

type ReviewResponse struct {
	ID        string    `json:"id"`
	UserName  string    `json:"userName"`
	Rating    int       `json:"rating"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"createdAt"`
}

type ReviewListResponse struct {
	Summary  RatingResponse   `json:"summary"`
	Items    []ReviewResponse `json:"items"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Total    int              `json:"total"`
}

type FacetsResponse struct {
	Sizes    []string `json:"sizes"`
	Colors   []string `json:"colors"`
	MinPrice int64    `json:"minPrice"`
	MaxPrice int64    `json:"maxPrice"`
}

func DisplayName(full string) string {
	parts := strings.Fields(full)
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	last := []rune(parts[len(parts)-1])
	return parts[0] + " " + string(last[0]) + "."
}

func ToStorePage(p *domain.StorePage) Page[StoreProductResponse] {
	items := make([]StoreProductResponse, 0, len(p.Items))
	for _, it := range p.Items {
		items = append(items, StoreProductResponse{
			ID: it.ID, CategoryID: it.CategoryID, Name: it.Name,
			MinPrice: it.MinPrice, MaxPrice: it.MaxPrice, InStock: it.InStock,
			ThumbnailURL: ImageURL(it.Thumbnail), Rating: it.Rating, ReviewCount: it.ReviewCount,
			CreatedAt: it.CreatedAt,
		})
	}
	return NewPage(items, p.Page, p.PageSize, p.Total)
}

// ToStoreProductDetail turns the variants' optional prices into real prices:
func ToStoreProductDetail(d *domain.ProductDetail) StoreProductDetailResponse {
	p := d.Product
	variants := make([]StoreVariantResponse, 0, len(p.Variants))
	inStock := false
	var minPrice, maxPrice int64
	for i, v := range p.Variants {
		price := p.BasePrice
		if v.Price != nil {
			price = *v.Price
		}
		if i == 0 || price < minPrice {
			minPrice = price
		}
		if i == 0 || price > maxPrice {
			maxPrice = price
		}
		if v.Stock > 0 {
			inStock = true
		}
		variants = append(variants, StoreVariantResponse{
			ID: v.ID, Size: v.Size, Color: v.Color, Price: price, Stock: v.Stock, InStock: v.Stock > 0,
		})
	}
	if len(p.Variants) == 0 {
		minPrice, maxPrice = p.BasePrice, p.BasePrice
	}

	images := make([]ImageResponse, 0, len(p.Images))
	for i := range p.Images {
		images = append(images, ToImageResponse(&p.Images[i]))
	}
	return StoreProductDetailResponse{
		ID: p.ID, CategoryID: p.CategoryID, Name: p.Name, Description: p.Description,
		MinPrice: minPrice, MaxPrice: maxPrice, InStock: inStock,
		Variants: variants, Images: images,
		Rating: RatingResponse{Average: d.Reviews.Average, Count: d.Reviews.Count},
	}
}

func ToReviewList(page *domain.ReviewPage, summary domain.ReviewSummary) ReviewListResponse {
	items := make([]ReviewResponse, 0, len(page.Items))
	for _, r := range page.Items {
		items = append(items, ReviewResponse{
			ID: r.ID, UserName: DisplayName(r.UserName), Rating: r.Rating, Comment: r.Comment, CreatedAt: r.CreatedAt,
		})
	}
	return ReviewListResponse{
		Summary:  RatingResponse{Average: summary.Average, Count: summary.Count},
		Items:    items,
		Page:     page.Page,
		PageSize: page.PageSize,
		Total:    page.Total,
	}
}

func ToFacetsResponse(f domain.StoreFacets) FacetsResponse {
	sizes, colors := f.Sizes, f.Colors
	if sizes == nil {
		sizes = []string{}
	}
	if colors == nil {
		colors = []string{}
	}
	return FacetsResponse{Sizes: sizes, Colors: colors, MinPrice: f.MinPrice, MaxPrice: f.MaxPrice}
}
