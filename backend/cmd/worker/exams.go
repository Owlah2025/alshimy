package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// examsTurn is the pause between two looks for attempts whose time is over (spec
// 007, FR-029). A result is right without the worker too: whoever reads an attempt
// ends it first.
const examsTurn = 5 * time.Second

func examJobs(service *exams.Service) []job {
	return []job{{"exam_end", func(ctx context.Context) error {
		_, err := service.EndOverdue(ctx)
		return err
	}}}
}

// accountJobs take away what is over: the forms that wait for a code hold a name
// and an address of somebody who may never have finished (spec 007, FR-005).
func accountJobs(pool *pgxpool.Pool) []job {
	return []job{{"email_code_cleanup", func(ctx context.Context) error {
		return identity.CleanEmailCodes(ctx, pool, time.Now())
	}}}
}
