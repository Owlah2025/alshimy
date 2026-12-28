package dashboard

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
)

// State is how a service does (contracts/http-api.md, *service*).
type State string

const (
	OK State = "ok"
	// Warn is 80 percent of a limit, or a sign that is older than twice its pause.
	Warn State = "warn"
	// Bad is a fault.
	Bad State = "bad"
	// Off is not set up.
	Off State = "off"
)

// How old a sign may be. The bot and the storage are looked after by the worker,
// once an hour and once a day; a backup is made every night.
const (
	botSignFor     = 2 * time.Hour
	storageSignFor = 48 * time.Hour
	backupSignFor  = 26 * time.Hour
)

type Services struct {
	YouTube  YouTube  `json:"youtube"`
	Email    Email    `json:"email"`
	Telegram Telegram `json:"telegram"`
	Storage  Storage  `json:"storage"`
	Video    Video    `json:"video"`
	Backup   Backup   `json:"backup"`
}

type YouTube struct {
	State     State      `json:"state"`
	Used      int        `json:"used"`
	Limit     int        `json:"limit"`
	CheckedAt *time.Time `json:"checked_at"`
	// Problem is a word of 004: of the channel's link, or of the last check.
	Problem *string `json:"problem"`
}

type Email struct {
	State State `json:"state"`
	// Sent counts since midnight UTC, as the provider does.
	Sent int `json:"sent"`
	// Limit is 0 without one.
	Limit   int64 `json:"limit"`
	Waiting int   `json:"waiting"`
	// Full says that answers wait for the next day.
	Full bool `json:"full"`
}

type Telegram struct {
	State   State `json:"state"`
	Waiting int   `json:"waiting"`
	// Since is when the bot stopped answering.
	Since     *time.Time `json:"since"`
	CheckedAt *time.Time `json:"checked_at"`
}

type Storage struct {
	State State `json:"state"`
	Bytes int64 `json:"bytes"`
	// Dollars is the price of a month with these files, without the backups.
	Dollars   float64    `json:"dollars"`
	CheckedAt *time.Time `json:"checked_at"`
}

type Video struct {
	State  State `json:"state"`
	Failed int   `json:"failed"`
	// Link is the page of the lesson whose film failed first.
	Link      *string `json:"link"`
	Preparing int     `json:"preparing"`
	Waiting   int     `json:"waiting"`
}

type Backup struct {
	State State      `json:"state"`
	At    *time.Time `json:"at"`
}

// check is a row of service_checks: what somebody wrote down who can see a service
// that the API cannot see.
type check struct {
	ok bool
	at time.Time

	waiting                   int
	since, pausedUntil        *time.Time
	publicBytes, privateBytes int64
}

type filmCounts struct {
	failed, preparing, waiting int
	firstFailed                *string
}

func (s *Service) checks(ctx context.Context) (map[string]*check, error) {
	rows, err := s.from.DB.Query(ctx, `
		SELECT name, ok, checked_at, COALESCE((detail->>'waiting')::int, 0),
		       (detail->>'since')::timestamptz, (detail->>'paused_until')::timestamptz,
		       COALESCE((detail->>'public_bytes')::bigint, 0), COALESCE((detail->>'private_bytes')::bigint, 0)
		  FROM service_checks`)
	if err != nil {
		return nil, fmt.Errorf("reading the services: %w", err)
	}
	found := map[string]*check{}
	var name string
	var row check
	if _, err := pgx.ForEachRow(rows, []any{
		&name, &row.ok, &row.at, &row.waiting, &row.since, &row.pausedUntil, &row.publicBytes, &row.privateBytes,
	}, func() error {
		kept := row
		found[name] = &kept
		return nil
	}); err != nil {
		return nil, fmt.Errorf("reading the services: %w", err)
	}
	return found, nil
}

func nearly(used, limit int64) bool { return limit > 0 && used*100 >= limit*80 }

func youTubeState(status live.Status) YouTube {
	detection := status.Detection
	youTube := YouTube{State: OK, Used: status.Usage.Units, Limit: status.Usage.Limit, CheckedAt: detection.CheckedAt}
	switch {
	case !detection.Connected:
		youTube.State = Off
	case detection.ChannelProblem != nil:
		youTube.State, youTube.Problem = Bad, detection.ChannelProblem
	case detection.Channel == nil:
		youTube.State = Off
	case detection.Problem != nil:
		youTube.State, youTube.Problem = Bad, detection.Problem
	case detection.State == "unknown", nearly(int64(youTube.Used), int64(youTube.Limit)):
		youTube.State = Warn
	}
	return youTube
}

func emailState(on bool, today questions.EmailsOfADay, limit int64, row *check, now time.Time) Email {
	if !on {
		return Email{State: Off, Limit: limit}
	}
	paused := row != nil && row.pausedUntil != nil && row.pausedUntil.After(now)
	email := Email{State: OK, Sent: today.Sent, Limit: limit, Waiting: today.Waiting}
	email.Full = paused || today.Waiting > 0 || limit > 0 && int64(today.Sent) >= limit
	if email.Full || nearly(int64(today.Sent), limit) {
		email.State = Warn
	}
	return email
}

func telegramState(row *check, now time.Time) Telegram {
	if row == nil {
		return Telegram{State: Off}
	}
	telegram := Telegram{State: OK, Waiting: row.waiting, CheckedAt: &row.at}
	switch {
	case !row.ok:
		telegram.State, telegram.Since = Bad, row.since
		if row.since == nil {
			telegram.Since = &row.at
		}
	case now.Sub(row.at) > botSignFor:
		telegram.State = Warn
	}
	return telegram
}

func storageState(row *check, now time.Time) Storage {
	if row == nil {
		return Storage{State: Off}
	}
	storage := Storage{State: OK, Bytes: row.publicBytes + row.privateBytes, CheckedAt: &row.at}
	storage.Dollars = dollarsAMonth(storage.Bytes, now)
	if now.Sub(row.at) > storageSignFor {
		storage.State = Warn
	}
	return storage
}

// The price of Cloudflare R2, looked up on 2026-12-22 (docs/product/
// OPERATIONS_COSTS.md): the first 10 GB are free. The new price is that of accounts
// opened in 2027; older ones pay it from 15 March 2027 on.
const (
	gigabyte       = 1e9
	freeGigabytes  = 10
	dollarsIn2026  = 0.015
	dollarsIn2027  = 0.0185
	yearOfNewPrice = 2027
)

func dollarsAMonth(bytes int64, now time.Time) float64 {
	price := dollarsIn2026
	if now.UTC().Year() >= yearOfNewPrice {
		price = dollarsIn2027
	}
	paid := max(0, float64(bytes)/gigabyte-freeGigabytes)
	return math.Round(paid*price*100) / 100
}

func videoState(films filmCounts) Video {
	video := Video{State: OK, Failed: films.failed, Link: films.firstFailed, Preparing: films.preparing, Waiting: films.waiting}
	if films.failed > 0 {
		video.State = Bad
	}
	return video
}

func backupState(row *check, now time.Time) Backup {
	if row == nil {
		return Backup{State: Off}
	}
	backup := Backup{State: OK, At: &row.at}
	if now.Sub(row.at) > backupSignFor {
		backup.State = Bad
	}
	return backup
}
