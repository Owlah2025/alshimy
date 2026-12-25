package questions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Service applies the rules about questions.
type Service struct {
	db         *pgxpool.Pool
	links      *Links
	recordings Recordings
	cairo      *time.Location
	now        func() time.Time
	code       func() (string, error)
}

func NewService(db *pgxpool.Pool, links *Links, recordings Recordings) (*Service, error) {
	if db == nil || links == nil || recordings == nil {
		return nil, errors.New("questions: a database, the key of the links and the storage are required")
	}
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		return nil, fmt.Errorf("questions: no time zone for Cairo: %w", err)
	}
	return &Service{db: db, links: links, recordings: recordings, cairo: cairo, now: time.Now, code: newCode}, nil
}

// dayIn is the date there, as the counts have it.
func dayIn(place *time.Location, at time.Time) string { return at.In(place).Format(time.DateOnly) }

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type reader interface {
	queryer
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// write runs one change in a transaction. What refuses it comes back as it is.
func (s *Service) write(ctx context.Context, change func(tx pgx.Tx) error) error {
	var refusal error
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		refusal = change(tx)
		return refusal
	})
	if refusal != nil {
		return refusal
	}
	if err != nil {
		return failed("beginning or ending", err)
	}
	return nil
}

// failed replaces an error of the database. PostgreSQL describes a refused row
// with its values, which here are an address and a question, and pgx repeats a
// value that it cannot send. What is left says which rule refused, or that the
// time was up.
func failed(doing string, err error) error {
	var refusal *pgconn.PgError
	switch {
	case errors.As(err, &refusal):
		return fmt.Errorf("questions: %s: PostgreSQL %s %s", doing, refusal.Code, refusal.ConstraintName)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("questions: %s: %w", doing, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("questions: %s: %w", doing, context.DeadlineExceeded)
	default:
		return fmt.Errorf("questions: %s: %T", doing, err)
	}
}
