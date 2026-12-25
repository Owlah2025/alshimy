package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// accountJobs take away what is over: the forms that wait for a code hold a name
// and an address of somebody who may never have finished (spec 007, FR-005).
func accountJobs(pool *pgxpool.Pool) []job {
	return []job{{"email_code_cleanup", func(ctx context.Context) error {
		return identity.CleanEmailCodes(ctx, pool, time.Now())
	}}}
}
