//go:build integration

package live

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

func (f *fixture) promos() *Promos {
	f.Helper()
	files, err := content.NewService(content.Options{DB: f.pool, PublicURL: func(key string) string { return "https://media.example/" + key }})
	f.must(err)
	promos, err := NewPromos(f.pool, files)
	f.must(err)
	promos.now = func() time.Time { return f.clock }
	return promos
}

func (f *fixture) picture() (version string) {
	f.Helper()
	asset, version := uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ($1::uuid, 'IMAGE', $2::uuid, 'PUBLIC')`, asset, f.actor.AccountID)
	f.exec(`INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version,
			content_type, size_bytes, public_key, original_filename)
		VALUES ($1::uuid, $2::uuid, 'IMAGE', 'READY', 'quarantine/' || $1, 'version', 'image/png', 1000, 'media/' || $2 || '/' || $1 || '.png', 'a.png')`, version, asset)
	return version
}

func (f *fixture) retired(version string) bool {
	f.Helper()
	return f.count(`SELECT count(*) FROM media_assets a JOIN media_asset_versions v ON v.logical_asset_id = a.id
		WHERE v.id = $1::uuid AND a.retired_at IS NOT NULL`, version) == 1
}

func promoInput(title, from, to string) PromoInput {
	return PromoInput{Title: content.Some(title), Link: content.Some("/series"), StartsOn: content.Some(from), EndsOn: content.Some(to)}
}

// FR-033: the days are days in Cairo, both included, and of two the one that
// started later is shown.
func TestPromoOfToday(t *testing.T) {
	f := newFixture(t)
	promos := f.promos()
	create := func(title, from, to string) Promo {
		promo, err := promos.Create(f.ctx, f.actor, promoInput(title, from, to))
		f.must(err)
		return promo
	}
	long := create("طويل", "2026-12-01", "2026-12-31")
	create("قصير", "2026-12-10", "2026-12-12")
	create("نفس اليوم", "2026-12-12", "2026-12-12")
	later := create("نفس اليوم، بعده", "2026-12-12", "2026-12-12")

	cairo, err := time.LoadLocation("Africa/Cairo")
	f.must(err)
	at := func(month time.Month, day, hour, minute, second int) time.Time {
		return time.Date(2026, month, day, hour, minute, second, 0, cairo)
	}
	for _, test := range []struct {
		at   time.Time
		want string
	}{
		{at(11, 30, 23, 59, 59), ""},
		{at(12, 1, 0, 0, 0), "طويل"},
		{at(12, 9, 23, 59, 59), "طويل"},
		{at(12, 10, 0, 0, 0), "قصير"},
		{at(12, 12, 0, 0, 0), "نفس اليوم، بعده"},
		{at(12, 12, 23, 59, 59), "نفس اليوم، بعده"},
		{at(12, 13, 0, 0, 0), "طويل"},
		{at(12, 31, 23, 59, 59), "طويل"},
		{time.Date(2027, 1, 1, 0, 0, 0, 0, cairo), ""},
	} {
		f.clock = test.at.UTC()
		current, err := promos.Current(f.ctx)
		f.must(err)
		got := ""
		if current != nil {
			got = current.Title
		}
		if got != test.want {
			t.Errorf("at %s the site shows %q, want %q", test.at, got, test.want)
		}
	}

	f.clock = at(12, 12, 12, 0, 0)
	list, err := promos.List(f.ctx)
	f.must(err)
	for index, want := range []struct {
		id    string
		shown bool
	}{{later.ID, true}, {}, {}, {long.ID, false}} {
		if promo := list[index]; promo.When != "now" || promo.Shown != want.shown || (want.id != "" && promo.ID != want.id) {
			t.Errorf("row %d = %+v", index, promo)
		}
	}
	f.clock = at(12, 11, 12, 0, 0)
	list, err = promos.List(f.ctx)
	f.must(err)
	if list[0].When != "later" || list[0].Shown || !list[2].Shown || list[3].When != "now" {
		t.Errorf("the day before: %+v", list)
	}
	f.clock = at(12, 20, 12, 0, 0)
	list, err = promos.List(f.ctx)
	f.must(err)
	if list[0].When != "over" || !list[3].Shown {
		t.Errorf("a week later: %+v", list)
	}
}

// The clock of Cairo moves in summer.
func TestPromoBeginsAtMidnightInSummer(t *testing.T) {
	f := newFixture(t)
	promos := f.promos()
	_, err := promos.Create(f.ctx, f.actor, promoInput("صيف", "2026-07-01", "2026-07-01"))
	f.must(err)
	for at, want := range map[time.Time]bool{
		time.Date(2026, 6, 30, 20, 59, 59, 0, time.UTC): false,
		time.Date(2026, 6, 30, 21, 0, 0, 0, time.UTC):   true,
		time.Date(2026, 7, 1, 20, 59, 59, 0, time.UTC):  true,
		time.Date(2026, 7, 1, 21, 0, 0, 0, time.UTC):    false,
	} {
		f.clock = at
		current, err := promos.Current(f.ctx)
		f.must(err)
		if (current != nil) != want {
			t.Errorf("at %s shown = %v", at, current != nil)
		}
	}
}

// FR-032: the picture is attached, replaced and let go like the cover of a series.
func TestPromoPicture(t *testing.T) {
	f := newFixture(t)
	promos := f.promos()
	f.clock = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	first, second, third := f.picture(), f.picture(), f.picture()

	input := promoInput("درس تجريبي", "2026-12-01", "2026-12-31")
	input.ImageAssetID = content.Some(first)
	promo, err := promos.Create(f.ctx, f.actor, input)
	f.must(err)
	if promo.Image == nil || promo.Image.AssetID != first || promo.Version != 1 {
		t.Fatalf("created = %+v", promo)
	}
	current, err := promos.Current(f.ctx)
	f.must(err)
	if current == nil || current.ImageURL == nil || !strings.HasSuffix(*current.ImageURL, "/"+first+".png") {
		t.Fatalf("shown = %+v", current)
	}
	// One file has one owner.
	_, err = promos.Create(f.ctx, f.actor, input)
	var refused *content.FieldError
	if !errors.As(err, &refused) || refused.Field != "image_asset_id" || refused.Code != content.CodeFileNotReady {
		t.Errorf("a picture that is used already: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM promos`); n != 1 {
		t.Errorf("%d announcements after a refusal", n)
	}

	// A change of the text leaves the picture.
	promo, err = promos.Update(f.ctx, f.actor, promo.ID, 1, PromoInput{Title: content.Some("درس تجريبي 2")})
	f.must(err)
	if promo.Image == nil || promo.Image.AssetID != first || f.retired(first) {
		t.Errorf("after a change of the title: %+v", promo)
	}
	promo, err = promos.Update(f.ctx, f.actor, promo.ID, 2, PromoInput{ImageAssetID: content.Some(second)})
	f.must(err)
	if promo.Image.AssetID != second || !f.retired(first) || f.retired(second) {
		t.Errorf("after another picture: %+v", promo)
	}
	promo, err = promos.Update(f.ctx, f.actor, promo.ID, 3, PromoInput{ImageAssetID: content.None[string]()})
	f.must(err)
	if promo.Image != nil || !f.retired(second) {
		t.Errorf("without a picture: %+v", promo)
	}
	promo, err = promos.Update(f.ctx, f.actor, promo.ID, 4, PromoInput{ImageAssetID: content.Some(third)})
	f.must(err)

	if _, err := promos.Update(f.ctx, f.actor, promo.ID, 4, PromoInput{}); !errors.Is(err, content.ErrEditConflict) {
		t.Errorf("an old version: %v", err)
	}
	if err := promos.Delete(f.ctx, f.actor, promo.ID, 4); !errors.Is(err, content.ErrEditConflict) {
		t.Errorf("deleting an old version: %v", err)
	}
	f.must(promos.Delete(f.ctx, f.actor, promo.ID, 5))
	if !f.retired(third) || f.count(`SELECT count(*) FROM promos`) != 0 {
		t.Error("the announcement or its picture is still there")
	}
	for _, id := range []string{promo.ID, "x"} {
		if err := promos.Delete(f.ctx, f.actor, id, 5); !errors.Is(err, content.ErrNotFound) {
			t.Errorf("deleting %q again: %v", id, err)
		}
	}
	for action, want := range map[string]int{"PROMO_CREATED": 1, "PROMO_UPDATED": 4, "PROMO_DELETED": 1} {
		if n := f.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND target_type = 'PROMO' AND target_id = $2
			AND actor_account_id = $3::uuid`, action, promo.ID, f.actor.AccountID); n != want {
			t.Errorf("%d events %s, want %d", n, action, want)
		}
	}
}
