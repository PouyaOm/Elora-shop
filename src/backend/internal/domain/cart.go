package domain

// CartItem is one line of a cart, with the product data needed to show it.
type CartItem struct {
	ID          string
	VariantID   string
	ProductID   string
	ProductName string
	Size        string
	Color       string
	SKU         string
	UnitPrice   int64
	Stock       int
	Quantity    int
	// Available is false when the variant or product was deleted or hidden after it was added.
	Available bool
	Thumbnail string
}

// LineTotal is the price of this line.
func (i CartItem) LineTotal() int64 { return i.UnitPrice * int64(i.Quantity) }

// Cart belongs to one logged-in user. Guest carts live in Redis, not in this model.
type Cart struct {
	ID     string
	UserID string
	Items  []CartItem
}

// Subtotal adds up the lines that can still be bought.
func (c *Cart) Subtotal() int64 {
	var sum int64
	for _, it := range c.Items {
		if it.Available {
			sum += it.LineTotal()
		}
	}
	return sum
}

// CartLine is a variant and a quantity, used when merging a guest cart into a user cart.
type CartLine struct {
	VariantID string
	Quantity  int
}

// ItemCount is the number of pieces that can still be bought.
func (c *Cart) ItemCount() int {
	n := 0
	for _, it := range c.Items {
		if it.Available {
			n += it.Quantity
		}
	}
	return n
}
