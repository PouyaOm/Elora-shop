package domain

// StockProblem describes one cart line that cannot be ordered.
type StockProblem struct {
	VariantID   string
	ProductName string
	Size        string
	Color       string
	Requested   int
	InStock     int
	Unavailable bool
}

// StockError lists every cart line that cannot be ordered, so the customer can fix them all at once.
type StockError struct {
	Problems []StockProblem
}

func (e *StockError) Error() string { return ErrOutOfStock.Code }

func (e *StockError) Is(target error) bool { return target == ErrOutOfStock }

// ValidationError lists the fields of a request that are wrong, by their JSON names.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string { return "VALIDATION_ERROR" }
