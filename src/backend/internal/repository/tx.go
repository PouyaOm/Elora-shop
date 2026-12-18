package repository

import "context"

// TxManager runs several repository calls as one database transaction.
// Repositories called with the ctx given to fn all take part in that transaction.
// If fn returns an error, everything is rolled back.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
