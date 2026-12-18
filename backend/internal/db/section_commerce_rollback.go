package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckSectionCommerceRollbackSafety is the preflight for 60 -> 59.
//
// 0060 down refuses on its own while any Section commerce data exists, but
// golang-migrate marks the target version dirty before running the SQL, so a
// refusal there would leave a dirty marker over an intact schema 60. Refusing
// here first keeps the marker exactly as it was. The conditions match the down
// migration's exactly.
func CheckSectionCommerceRollbackSafety(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("database pool is required")
	}
	var present bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM purchase_requests
		                WHERE target_kind = 'SECTION' OR credit_minor_units > 0
		                   OR amount_received_minor_units IS NOT NULL)
		    OR EXISTS (SELECT 1 FROM purchase_request_credit_lines)
		    OR EXISTS (SELECT 1 FROM purchase_credit_consumptions)
		    OR EXISTS (SELECT 1 FROM course_section_identities WHERE listed_for_sale)
		    OR EXISTS (SELECT 1 FROM entitlements
		                WHERE scope_kind = 'SECTION'
		                  AND grant_source IN ('PURCHASE_REQUEST', 'BUNDLE_PURCHASE'))
	`).Scan(&present); err != nil {
		return fmt.Errorf("checking section commerce rollback safety: %w", err)
	}
	if present {
		return errors.New("cannot roll back 0060: Section commerce data exists; " +
			"retain schema 60, or export it through an approved, audited operation first")
	}
	return nil
}
