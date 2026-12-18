package domain

import "time"

// Review is a rating and comment of a buyer for a product.
type Review struct {
	ID        string
	UserID    string
	UserName  string
	ProductID string
	Rating    int
	Comment   string
	CreatedAt time.Time
}

// ReviewSummary is the review count and average rating of a product.
type ReviewSummary struct {
	Count   int
	Average float64
}

// ReviewPage is one page of reviews.
type ReviewPage struct {
	Items    []Review
	Page     int
	PageSize int
	Total    int
}
