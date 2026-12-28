package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/email"
	"github.com/Owlah2025/alshimy/backend/internal/exams"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/telegram"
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
// and an address of somebody who may never have finished (spec 007, FR-005), and an
// email its address (FR-047).
func accountJobs(pool *pgxpool.Pool) []job {
	return []job{{"email_code_cleanup", func(ctx context.Context) error {
		return identity.CleanEmailCodes(ctx, pool, time.Now())
	}}, {"telegram_link_cleanup", func(ctx context.Context) error {
		return identity.CleanTelegramLinks(ctx, pool, time.Now())
	}}, {"email_address_cleanup", func(ctx context.Context) error {
		return email.DeleteOldAddresses(ctx, pool)
	}}}
}

// buildNotices is who brings released results to Telegram. bot is nil without a token.
func buildNotices(pool *pgxpool.Pool, bot *telegram.Client, publicOrigin string) (*exams.Notices, error) {
	if bot == nil {
		return exams.NewNotices(pool, nil, publicOrigin)
	}
	return exams.NewNotices(pool, bot, publicOrigin)
}

// noticeJobs sends what is due, one message after the other (FR-041).
func noticeJobs(notices *exams.Notices) []job {
	return []job{{"exam_notices", func(ctx context.Context) error {
		for ctx.Err() == nil {
			if sent, err := notices.Send(ctx); err != nil || !sent {
				return err
			}
		}
		return nil
	}}}
}
