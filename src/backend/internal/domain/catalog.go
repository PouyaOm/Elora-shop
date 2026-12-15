package domain

import "time"

type ProductStatus string
const (
	ProductActive ProductStatus = "active"
	ProductHidden ProductStatus = "hidden"
)

type Category struct {
	ID        string
	Name      string
	Slug      string
	ParentID  *string
	CreatedAt time.Time
}

type Product struct {
	ID          string
	CategoryID  string
	Name        string
	Description string
	BasePrice   int64
	Status      ProductStatus
	CreatedAt   time.Time
	Variants    []Variant
	Images      []ProductImage
}

// A nil Price means the product's base price is used.
type Variant struct {
	ID        string
	ProductID string
	Size      string
	Color     string
	SKU       string
	Price     *int64
	Stock     int
}

type ProductImage struct {
	ID        string
	ProductID string
	FilePath  string
	SortOrder int
}

type ProductSummary struct {
	ID         string
	CategoryID string
	Name       string
	BasePrice  int64
	Status     ProductStatus
	TotalStock int
	Thumbnail  string
	CreatedAt  time.Time
}

type ProductFilter struct {
	Page       int
	PageSize   int
	CategoryID string
	Status     string
	Query      string
}

func (f ProductFilter) Offset() int { return (f.Page - 1) * f.PageSize }

type ProductPage struct {
	Items    []ProductSummary
	Page     int
	PageSize int
	Total    int
}
