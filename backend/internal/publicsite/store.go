// Package publicsite reads what any visitor may see, and nothing else.
//
// It reads content only through the views public_series and public_items, which
// hold the one definition of "public" (spec 003, research R1). It never writes,
// and source_guard_test.go fails when its SQL names the tables behind the views.
package publicsite

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"
)

// PageSize is the length of one page of every long list.
const PageSize = 50

// maxShareImageBytes is the largest cover used as the picture of a shared link:
// WhatsApp drops bigger ones, and the site then uses its own (research R13).
const maxShareImageBytes = 600 * 1024

// ErrNotFound is the one answer for a record that does not exist, is a draft, is
// hidden or is deleted. A visitor cannot tell which (BR-C1, FR-002).
var ErrNotFound = errors.New("no public record")

// Store answers the public pages.
type Store struct {
	db        *pgxpool.Pool
	publicURL func(key string) string
}

func NewStore(db *pgxpool.Pool, publicURL func(key string) string) (*Store, error) {
	if db == nil || publicURL == nil {
		return nil, errors.New("the public store requires a database and the address of public files")
	}
	return &Store{db: db, publicURL: publicURL}, nil
}

// address is a name as it is stored: 002 saves address names in NFC.
func address(slug string) string { return norm.NFC.String(slug) }

// offsetOf is where a page starts. A page past the end does not exist; the first
// page of an empty list does.
func offsetOf(page, total int) (int, error) { return offsetIn(page, total, PageSize) }

// offsetIn is offsetOf for pages of another length.
func offsetIn(page, total, size int) (int, error) {
	last := max(1, (total+size-1)/size)
	if page < 1 || page > last {
		return 0, ErrNotFound
	}
	return (page - 1) * size, nil
}

// one turns "no row" into the one answer for anything that is not public.
func one(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", what, err)
	}
	return nil
}

// collect reads every row, and gives an empty list instead of null.
func collect[T any](ctx context.Context, db *pgxpool.Pool, what string, scan func(pgx.CollectableRow) (T, error), sql string, args ...any) ([]T, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", what, err)
	}
	list, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", what, err)
	}
	if list == nil {
		list = []T{}
	}
	return list, nil
}

// storedFile is a file as its row has it; every field is null when the record
// has no file, or one that is not published.
type storedFile struct {
	key, contentType *string
	size             *int64
}

func (s *Store) file(stored storedFile) *File {
	if stored.key == nil || stored.contentType == nil || stored.size == nil {
		return nil
	}
	return &File{URL: s.publicURL(*stored.key), ContentType: *stored.contentType, SizeBytes: *stored.size}
}

func (s *Store) shareImage(stored storedFile) *string {
	cover := s.file(stored)
	if cover == nil || cover.SizeBytes > maxShareImageBytes {
		return nil
	}
	return &cover.URL
}
