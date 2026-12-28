// Package dashboard reads what an admin has to know at a glance (spec 006, US9). It
// owns no question, no lesson and no file, and changes none. Two numbers are its
// own: how often lessons were played, and how much the storage holds.
package dashboard

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/publicsite"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
)

// films are the films on their way into lessons, as the content admin lists them.
type films interface {
	VideoUploads(ctx context.Context) ([]content.LessonVideoUpload, error)
}

type liveScreen interface {
	Status(ctx context.Context) (live.Status, error)
}

type announcements interface {
	Current(ctx context.Context) (*live.PublicPromo, error)
}

type frontPage interface {
	Hero(ctx context.Context) (*publicsite.HeroSeries, error)
}

// Options is what the board is read from.
type Options struct {
	DB     *pgxpool.Pool
	Films  films
	Live   liveScreen
	Promos announcements
	Site   frontPage
	// EmailsOn says that emails are switched on. EmailDailyLimit is how many the
	// provider takes on one day, and 0 without a limit.
	EmailsOn        bool
	EmailDailyLimit int64
}

type Service struct {
	from  Options
	cairo *time.Location
	now   func() time.Time
}

func NewService(options Options) (*Service, error) {
	if options.DB == nil || options.Films == nil || options.Live == nil || options.Promos == nil || options.Site == nil {
		return nil, errors.New("the dashboard needs the database, the films, the live screen, the announcements and the front page")
	}
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		return nil, fmt.Errorf("the dashboard has no time zone for Cairo: %w", err)
	}
	return &Service{from: options, cairo: cairo, now: time.Now}, nil
}

// Board is the whole of «الرئيسية».
type Board struct {
	// Admin is the name of who reads it, for the greeting.
	Admin string       `json:"admin"`
	Live  *live.Stream `json:"live"`
	// Hero is what the front page opens with while nothing is live.
	Hero      *Hero      `json:"hero"`
	Attention Waiting    `json:"attention"`
	Week      Week       `json:"week"`
	Activity  []Activity `json:"activity"`
	Services  Services   `json:"services"`
}

type Hero struct {
	Title string `json:"title"`
}

func (s *Service) Board(ctx context.Context, admin string) (Board, error) {
	var board Board
	now := s.now()
	if err := s.from.DB.QueryRow(ctx, `SELECT display_name FROM accounts WHERE id = $1`, admin).Scan(&board.Admin); err != nil {
		return board, fmt.Errorf("reading the name of an admin: %w", err)
	}
	screen, err := s.from.Live.Status(ctx)
	if err != nil {
		return board, err
	}
	board.Live = screen.Shown
	if board.Hero, err = s.hero(ctx); err != nil {
		return board, err
	}
	onTheirWay, err := s.filmsOnTheirWay(ctx)
	if err != nil {
		return board, err
	}
	if board.Attention, err = s.waiting(ctx, onTheirWay); err != nil {
		return board, err
	}
	if board.Week, err = s.week(ctx, now); err != nil {
		return board, err
	}
	if board.Activity, err = s.lastActivities(ctx); err != nil {
		return board, err
	}
	signs, err := s.checks(ctx)
	if err != nil {
		return board, err
	}
	var today questions.EmailsOfADay
	if today, err = questions.EmailsToday(ctx, s.from.DB, now); err != nil {
		return board, err
	}
	board.Services = Services{
		YouTube: youTubeState(screen), Email: emailState(s.from.EmailsOn, today, s.from.EmailDailyLimit, signs["email"], now),
		Telegram: telegramState(signs["telegram"], now), Storage: storageState(signs["storage"], now),
		Video: videoState(onTheirWay), Backup: backupState(signs["backup"], now),
	}
	return board, nil
}

// hero is the announcement of today, or else the series that the front page opens
// with (BR-L1).
func (s *Service) hero(ctx context.Context) (*Hero, error) {
	promo, err := s.from.Promos.Current(ctx)
	if err != nil {
		return nil, err
	}
	if promo != nil {
		return &Hero{Title: promo.Title}, nil
	}
	series, err := s.from.Site.Hero(ctx)
	if err != nil || series == nil {
		return nil, err
	}
	return &Hero{Title: series.Title}, nil
}
