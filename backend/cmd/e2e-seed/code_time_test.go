//go:build !production

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ageCode makes the last code of a form older, with or without an account behind
// the form, so that a browser journey reaches "send again" and the end of a code
// without waiting for them. The counts of codes keep their times: an order of a
// test gives nobody a code more.
func ageCode(ctx context.Context, databaseURL, form string, by time.Duration) error {
	if by <= 0 || by > time.Hour {
		return fmt.Errorf("a code gets up to an hour older, not %s", by)
	}
	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer connection.Close(ctx)
	moved, err := connection.Exec(ctx, `
		UPDATE email_codes SET created_at = created_at - $2::interval, sent_at = sent_at - $2::interval, expires_at = expires_at - $2::interval
		 WHERE id = $1::uuid`, form, by)
	if err != nil {
		return err
	}
	if moved.RowsAffected() != 1 {
		return fmt.Errorf("there is no form with this id")
	}
	return nil
}
