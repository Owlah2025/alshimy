package content

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Term is a علم or a standalone item type: a name in an ordered list.
type Term struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	SortOrder int    `json:"sort_order"`
	Version   int    `json:"version"`
	// UsageCount is the live series and items using it, and the questions (spec
	// 006); DeletedUsageCount the deleted ones that can still be restored. Either
	// keeps it from deletion.
	UsageCount        int `json:"usage_count"`
	DeletedUsageCount int `json:"deleted_usage_count"`
}

type TermInput struct {
	Name Optional[string] `json:"name"`
	Slug Optional[string] `json:"slug"`
}

// Vocabulary is one of the two lists. The zero value is not usable.
type Vocabulary struct{ table, target, action, fallback, usage string }

var (
	// Categories are the علوم (BR-C2).
	Categories = Vocabulary{
		table: "categories", target: "CATEGORY", action: "CATEGORY", fallback: "علم",
		usage: `SELECT deleted_at FROM series WHERE category_id = t.id UNION ALL SELECT deleted_at FROM items WHERE category_id = t.id
			UNION ALL SELECT NULL FROM questions WHERE category_id = t.id`,
	}
	// ItemTypes are the standalone item types (BR-C1).
	ItemTypes = Vocabulary{
		table: "item_types", target: "ITEM_TYPE", action: "ITEM_TYPE", fallback: "نوع",
		usage: `SELECT deleted_at FROM items WHERE item_type_id = t.id`,
	}
)

func (v Vocabulary) selectSQL() string {
	return `SELECT t.id::text, t.name, t.slug, t.sort_order, t.version, u.live, u.deleted
		FROM ` + v.table + ` t CROSS JOIN LATERAL (
			SELECT count(*) FILTER (WHERE deleted_at IS NULL)::int AS live,
			       count(*) FILTER (WHERE deleted_at IS NOT NULL)::int AS deleted
			  FROM (` + v.usage + `) used) u `
}

func scanTerm(row pgx.CollectableRow) (Term, error) {
	var t Term
	err := row.Scan(&t.ID, &t.Name, &t.Slug, &t.SortOrder, &t.Version, &t.UsageCount, &t.DeletedUsageCount)
	return t, err
}

func (s *Service) ListTerms(ctx context.Context, v Vocabulary) ([]Term, error) {
	return collect(ctx, s.db, scanTerm, v.selectSQL()+`ORDER BY t.sort_order, t.created_at, t.id`)
}

// lockTerm reads a term for a change and refuses a stale version.
func (v Vocabulary) lock(ctx context.Context, tx pgx.Tx, id string, version int) (Term, error) {
	if err := knownID(id); err != nil {
		return Term{}, err
	}
	term, err := one(ctx, tx, scanTerm, v.selectSQL()+`WHERE t.id = $1::uuid FOR UPDATE OF t`, id)
	if err != nil {
		return Term{}, err
	}
	if term.Version != version {
		return Term{}, ErrEditConflict
	}
	return term, nil
}

func (v Vocabulary) slugTaken(ctx context.Context, tx pgx.Tx, exceptID string) func(string) (bool, error) {
	return func(slug string) (bool, error) {
		return exists(ctx, tx, `SELECT 1 FROM `+v.table+` WHERE slug = $1 AND id::text <> $2`, slug, exceptID)
	}
}

func (s *Service) CreateTerm(ctx context.Context, actor Actor, v Vocabulary, input TermInput) (Term, error) {
	var created Term
	err := s.write(ctx, func(tx pgx.Tx) error {
		name, err := requiredText("name", input.Name.Value, maxName)
		if err != nil {
			return err
		}
		slug, err := chooseSlug(input.Slug, name, v.fallback, v.slugTaken(ctx, tx, ""))
		if err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO `+v.table+` (name, slug, sort_order)
			SELECT $1, $2, COALESCE(max(sort_order), 0) + 1 FROM `+v.table+` RETURNING id::text`, name, slug).Scan(&id); err != nil {
			return fmt.Errorf("creating %s: %w", v.table, err)
		}
		if created, err = one(ctx, tx, scanTerm, v.selectSQL()+`WHERE t.id = $1::uuid`, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, v.action+"_CREATED", v.target, id, 1, map[string]any{"name": name, "slug": slug})
	})
	return created, err
}

func (s *Service) UpdateTerm(ctx context.Context, actor Actor, v Vocabulary, id string, version int, input TermInput) (Term, error) {
	var updated Term
	err := s.write(ctx, func(tx pgx.Tx) error {
		term, err := v.lock(ctx, tx, id, version)
		if err != nil {
			return err
		}
		name, slug := term.Name, term.Slug
		if input.Name.Set {
			if name, err = requiredText("name", input.Name.Value, maxName); err != nil {
				return err
			}
		}
		// Renaming keeps the address: links to it stay valid.
		if input.Slug.Set {
			if slug, err = chooseSlug(input.Slug, name, v.fallback, v.slugTaken(ctx, tx, id)); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE `+v.table+` SET name = $2, slug = $3, version = version + 1, updated_at = now() WHERE id = $1::uuid`, id, name, slug); err != nil {
			return fmt.Errorf("updating %s: %w", v.table, err)
		}
		if updated, err = one(ctx, tx, scanTerm, v.selectSQL()+`WHERE t.id = $1::uuid`, id); err != nil {
			return err
		}
		diff := changes{}
		diff.add("name", term.Name, name)
		diff.add("slug", term.Slug, slug)
		return s.audit(ctx, tx, actor, v.action+"_UPDATED", v.target, id, updated.Version, map[string]any{"changes": diff})
	})
	return updated, err
}

// OrderTerms sets the whole order. The list must name every term exactly once,
// so an order made before someone added or removed one is refused.
func (s *Service) OrderTerms(ctx context.Context, actor Actor, v Vocabulary, ids []string) ([]Term, error) {
	var ordered []Term
	err := s.write(ctx, func(tx pgx.Tx) error {
		current, err := collect(ctx, tx, pgx.RowTo[string], `SELECT id::text FROM `+v.table+` ORDER BY id FOR UPDATE`)
		if err != nil {
			return err
		}
		if err := sameSet(current, ids); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE `+v.table+` t SET sort_order = o.position, updated_at = now()
			FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, position) WHERE t.id = o.id`, ids); err != nil {
			return fmt.Errorf("ordering %s: %w", v.table, err)
		}
		if ordered, err = collect(ctx, tx, scanTerm, v.selectSQL()+`ORDER BY t.sort_order, t.created_at, t.id`); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, v.action+"_REORDERED", v.target, "all", 0, map[string]any{"order": ids})
	})
	return ordered, err
}

func (s *Service) DeleteTerm(ctx context.Context, actor Actor, v Vocabulary, id string, version int) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		term, err := v.lock(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if used := term.UsageCount + term.DeletedUsageCount; used > 0 {
			return &InUseError{Count: used}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM `+v.table+` WHERE id = $1::uuid`, id); err != nil {
			return fmt.Errorf("deleting %s: %w", v.table, err)
		}
		return s.audit(ctx, tx, actor, v.action+"_DELETED", v.target, id, version, map[string]any{"name": term.Name, "slug": term.Slug})
	})
}

func sameSet(current, wanted []string) error {
	a, b := slices.Clone(current), slices.Clone(wanted)
	slices.Sort(a)
	slices.Sort(b)
	if !slices.Equal(a, b) {
		return ErrEditConflict
	}
	return nil
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func collect[T any](ctx context.Context, db querier, scan pgx.RowToFunc[T], query string, args ...any) ([]T, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("reading content: %w", err)
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, fmt.Errorf("reading content: %w", err)
	}
	if out == nil {
		out = []T{}
	}
	return out, nil
}

func one[T any](ctx context.Context, db querier, scan pgx.RowToFunc[T], query string, args ...any) (T, error) {
	var zero T
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return zero, fmt.Errorf("reading content: %w", err)
	}
	value, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, ErrNotFound
	}
	if err != nil {
		return zero, fmt.Errorf("reading content: %w", err)
	}
	return value, nil
}
