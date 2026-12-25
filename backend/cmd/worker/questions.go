package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
)

// answersTurn is the pause between two answers that go out (spec 006,
// contracts/delivery.md). One at a time stays under what a service takes a second.
const answersTurn = 2 * time.Second

// buildCourier is who brings answers to their askers, and nil while emails are
// switched off.
func buildCourier(pool *pgxpool.Pool, cfg *config.Config) (*questions.Courier, error) {
	if !cfg.Email().Enabled() {
		return nil, nil
	}
	links, err := questions.NewLinks(cfg.Questions().Key())
	if err != nil {
		return nil, err
	}
	renderer, sender, err := buildEmail(cfg)
	if err != nil {
		return nil, err
	}
	return questions.NewCourier(pool, links, &questions.Post{Sender: sender, Renderer: renderer, DailyLimit: cfg.Questions().EmailDailyLimit()})
}

// answerJobs brings one answer at each turn.
func answerJobs(courier *questions.Courier) []job {
	return []job{{"answer_delivery", func(ctx context.Context) error {
		_, err := courier.Deliver(ctx)
		return err
	}}}
}
