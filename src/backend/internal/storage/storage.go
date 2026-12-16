package storage

import (
	"context"
	"io"
)

type Storage interface {
	Save(ctx context.Context, name string, r io.Reader) error
	// Delete removes a file. A missing file is not an error.
	Delete(ctx context.Context, name string) error
}
