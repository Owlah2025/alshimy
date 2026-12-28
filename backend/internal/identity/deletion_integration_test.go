//go:build integration

package identity

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// FR-004, FR-012: a form for a new password that is open while its account is
// deleted is a decoy from then on: the right code is a wrong one. A new account for
// the address is not touched by it.
func TestAnOpenCodeAfterTheAccountIsDeleted(t *testing.T) {
	const email = "student@example.com"
	d := newCodeDesk(t, 0)
	insertSessionAccount(t, d.pool, email, StatusActive, true)
	form := d.mustAsk(resetCode, email, place(1))
	code := d.code(form.ChallengeID)
	deleteAccounts(d)
	if n := d.count(`SELECT count(*) FROM email_codes WHERE NOT decoy OR num_nonnulls(account_id, normalized_email, email, full_name, password_hash) > 0`); n != 0 {
		t.Errorf("%d forms still name somebody", n)
	}
	ownerSignsUp(d, email)
	if err := d.try(resetCode, form.ChallengeID, code); !errors.Is(err, ErrOTPInvalid) {
		t.Errorf("the right code of the deleted account = %v", err)
	}
	if n := d.count(`SELECT count(*) FROM accounts WHERE normalized_email = $1 AND status = 'ACTIVE'`, email); n != 1 {
		t.Errorf("%d accounts have the address", n)
	}
}

// FR-047: a form that is asked for in the moment of the deleting comes before all of
// it or after all of it. None stays behind with the account.
func TestAFormInTheMomentOfDeleting(t *testing.T) {
	const email = "student@example.com"
	for round := range 8 {
		d := newCodeDesk(t, 0)
		insertSessionAccount(t, d.pool, email, StatusActive, true)
		var asking sync.WaitGroup
		for n := range 3 {
			asking.Go(func() {
				time.Sleep(time.Duration(round*n) * 2 * time.Millisecond)
				if _, err := d.ask(resetCode, email, place(n+1)); err != nil && !errors.Is(err, ErrCodeLimitReached) {
					t.Errorf("asking = %v", err)
				}
			})
		}
		time.Sleep(time.Duration(round) * time.Millisecond)
		deleteAccounts(d)
		asking.Wait()
		if n := d.count(`SELECT count(*) FROM email_codes WHERE NOT decoy OR account_id IS NOT NULL`); n != 0 {
			t.Errorf("round %d: %d forms name the deleted account", round, n)
		}
	}
}
