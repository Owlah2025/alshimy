package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/logging"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
	"github.com/Owlah2025/alshimy/backend/internal/telegram"
)

// answersTurn is the pause between two answers that go out (spec 006,
// contracts/delivery.md). One at a time stays under what a service takes a second.
const answersTurn = 2 * time.Second

// The bot is looked after every hour, and sooner while something is wrong with it:
// a worker can start before its network does.
const (
	botWellTurn = time.Hour
	botIllTurn  = 5 * time.Minute
)

// buildBot is the way to Telegram, and nil without a token.
func buildBot(cfg *config.Config) (*telegram.Client, error) {
	settings := cfg.Questions()
	if !settings.HasBot() {
		return nil, nil
	}
	return telegram.New(telegram.Options{Token: settings.BotToken(), WebhookSecret: settings.WebhookSecret(), BaseURL: settings.TelegramAPIBaseURL()})
}

// lookAfterBot does so until the worker stops.
func lookAfterBot(ctx context.Context, pool *pgxpool.Pool, bot *telegram.Client, publicOrigin string, logger *logging.Logger) {
	for {
		well, err := questions.LookAfterBot(ctx, pool, bot, publicOrigin)
		if err != nil && ctx.Err() == nil {
			logger.WorkerFailed(logging.WorkerFailureEvent{Operation: "telegram_bot", ErrorClass: logging.ErrorClassOf(err), RetryCount: -1, MaxRetry: -1})
		}
		pause := botIllTurn
		if well {
			pause = botWellTurn
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// buildCourier is who brings answers to their askers, and nil while emails are
// switched off and there is no bot.
func buildCourier(pool *pgxpool.Pool, cfg *config.Config, bot *telegram.Client, recordings questions.Recordings) (*questions.Courier, error) {
	var post *questions.Post
	if cfg.Email().Enabled() {
		renderer, sender, err := buildEmail(cfg)
		if err != nil {
			return nil, err
		}
		post = &questions.Post{Sender: sender, Renderer: renderer, DailyLimit: cfg.Questions().EmailDailyLimit()}
	}
	var chats *questions.Chats
	if bot != nil {
		chats = &questions.Chats{Bot: bot, Recordings: recordings, PublicOrigin: cfg.PublicOrigin()}
	}
	if post == nil && chats == nil {
		return nil, nil
	}
	links, err := questions.NewLinks(cfg.Questions().Key())
	if err != nil {
		return nil, err
	}
	return questions.NewCourier(pool, links, post, chats)
}

// answerJobs brings one answer at each turn.
func answerJobs(courier *questions.Courier) []job {
	return []job{{"answer_delivery", func(ctx context.Context) error {
		_, err := courier.Deliver(ctx)
		return err
	}}}
}
