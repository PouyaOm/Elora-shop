package domain

import "time"

type StoreSort string

const (
	SortNewest    StoreSort = "newest"
	SortPriceAsc  StoreSort = "price_asc"
	SortPriceDesc StoreSort = "price_desc"
	SortRating    StoreSort = "rating"
)

func (s StoreSort) Valid() bool {
	switch s {
	case SortNewest, SortPriceAsc, SortPriceDesc, SortRating:
		return true
	}
	return false
}

// StoreFilter describes one page of the storefront product list. Empty fields mean "any".
type StoreFilter struct {
	Page       int
	PageSize   int
	CategoryID string 
	Size       string
	Color      string
	MinPrice   *int64
	MaxPrice   *int64
	InStock    bool
	Query      string
	Sort       StoreSort
}

func (f StoreFilter) Offset() int { return (f.Page - 1) * f.PageSize }

// StoreProduct is one card of the storefront list.
type StoreProduct struct {
	ID          string
	CategoryID  string
	Name        string
	MinPrice    int64
	MaxPrice    int64
	InStock     bool
	Thumbnail   string
	Rating      float64
	ReviewCount int
	CreatedAt   time.Time
}

// StorePage is one page of the storefront list.
type StorePage struct {
	Items    []StoreProduct
	Page     int
	PageSize int
	Total    int
}

// StoreFacets lists what a visitor can filter by.
type StoreFacets struct {
	Sizes    []string
	Colors   []string
	MinPrice int64
	MaxPrice int64
}

// ProductDetail is a sellable product with its variants, images and rating.
type ProductDetail struct {
	Product *Product
	Reviews ReviewSummary
}
