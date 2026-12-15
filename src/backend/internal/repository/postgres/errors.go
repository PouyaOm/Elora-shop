package postgres

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

func asPgError(err error) *pgconn.PgError {
	var e *pgconn.PgError
	if errors.As(err, &e) {
		return e
	}
	return nil
}

func uniqueViolation(err error) (string, bool) {
	if e := asPgError(err); e != nil && e.Code == "23505" {
		return e.ConstraintName, true
	}
	return "", false
}

func isForeignKeyViolation(err error) bool {
	e := asPgError(err)
	return e != nil && e.Code == "23503"
}
