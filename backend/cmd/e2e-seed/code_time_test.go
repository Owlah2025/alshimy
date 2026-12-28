//go:build !production

package main

import (
	"context"
	"errors"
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
	return moveOne(ctx, databaseURL, "there is no form with this id", `
		UPDATE email_codes SET created_at = created_at - $2::interval, sent_at = sent_at - $2::interval, expires_at = expires_at - $2::interval
		 WHERE id = $1::uuid`, form, by)
}

// ageSignIn makes the last sign-in of an account older, so that a journey meets
// the question for the password again. The session itself stays as long as it was.
func ageSignIn(ctx context.Context, databaseURL, email string, by time.Duration) error {
	if by <= 0 || by > time.Hour {
		return fmt.Errorf("a sign-in gets up to an hour older, not %s", by)
	}
	return moveOne(ctx, databaseURL, "nobody is signed in with this address", `
		UPDATE sessions SET authenticated_at = authenticated_at - $2::interval, reauthenticated_at = reauthenticated_at - $2::interval
		 WHERE id = (SELECT s.id FROM sessions s JOIN accounts a ON a.id = s.account_id
		              WHERE a.normalized_email = $1 AND s.state = 'ACTIVE' ORDER BY s.created_at DESC LIMIT 1)`, email, by)
}

// moveOne changes the times of exactly one row.
func moveOne(ctx context.Context, databaseURL, missing, statement string, arguments ...any) error {
	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer connection.Close(ctx)
	moved, err := connection.Exec(ctx, statement, arguments...)
	if err != nil {
		return err
	}
	if moved.RowsAffected() != 1 {
		return errors.New(missing)
	}
	return nil
}
