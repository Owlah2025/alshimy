//go:build integration

package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/edgecache"
)

const (
	adminDSN = "postgres://alshimy:alshimy@localhost:5432/postgres?sslmode=disable"
	dbName   = "alshimy_content_test"
	testDSN  = "postgres://alshimy:alshimy@localhost:5432/" + dbName + "?sslmode=disable"
)

type fixture struct {
	*testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	service *Service
	actor   Actor
	// second is another admin, for rights that are equal (BR-A6).
	second Actor
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	for _, statement := range []string{
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '" + dbName + "'",
		"DROP DATABASE IF EXISTS " + dbName, "CREATE DATABASE " + dbName,
	} {
		if _, err := admin.Exec(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	_, file, _, _ := runtime.Caller(0)
	m, err := migrate.New("file://"+filepath.ToSlash(filepath.Join(filepath.Dir(file), "../db/migrations")), testDSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Up(); err != nil {
		t.Fatal(err)
	}
	_, _ = m.Close()
	pool, err := pgxpool.New(ctx, testDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	service, err := NewService(Options{DB: pool, PublicURL: func(key string) string { return "https://media.example.test/" + key }})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{T: t, ctx: ctx, pool: pool, service: service}
	f.actor, f.second = f.account("first"), f.account("second")
	return f
}

func (f *fixture) account(name string) Actor {
	f.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, `INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ($1, $1, 'ADMIN', 'ACTIVE', $2, now()) RETURNING id::text`, name+"@example.test", name).Scan(&id); err != nil {
		f.Fatal(err)
	}
	return Actor{AccountID: id, CorrelationID: "test-request"}
}

// file stores a finished upload, as the media pipeline leaves one.
func (f *fixture) file(kind string) string {
	f.Helper()
	id := uuid.NewString()
	types := map[string][2]string{"AUDIO": {"audio/mpeg", "mp3"}, "DOCUMENT": {"application/pdf", "pdf"}, "IMAGE": {"image/png", "png"}}
	var duration *int
	if kind == "AUDIO" {
		seconds := 183
		duration = &seconds
	}
	if _, err := f.pool.Exec(f.ctx, `
		WITH asset AS (INSERT INTO media_assets (kind, owner_account_id, visibility) VALUES ($2::media_asset_kind, $3::uuid, 'PUBLIC') RETURNING id)
		INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version, content_type,
		                                  size_bytes, duration_sec, public_key, original_filename)
		SELECT $1::uuid, asset.id, $2::media_asset_kind, 'READY', 'quarantine/x/' || $1 || '/source', 'version:' || $1, $4, 1000, $5, $6, $7 FROM asset
	`, id, kind, f.actor.AccountID, types[kind][0], duration,
		"media/"+uuid.NewString()+"/"+uuid.NewString()+"."+types[kind][1], "file."+types[kind][1]); err != nil {
		f.Fatalf("storing a %s file: %v", kind, err)
	}
	return id
}

func (f *fixture) category(name string) Term {
	f.Helper()
	term, err := f.service.CreateTerm(f.ctx, f.actor, Categories, TermInput{Name: Some(name)})
	if err != nil {
		f.Fatal(err)
	}
	return term
}

func (f *fixture) series(title string, category Term) Series {
	f.Helper()
	series, err := f.service.CreateSeries(f.ctx, f.actor, SeriesInput{Title: Some(title), CategoryID: Some(category.ID)})
	if err != nil {
		f.Fatal(err)
	}
	return series
}

func (f *fixture) lesson(series Series, number int) Item {
	f.Helper()
	item, err := f.service.CreateLesson(f.ctx, f.actor, series.ID, lessonInput(number))
	if err != nil {
		f.Fatalf("lesson %d: %v", number, err)
	}
	return item
}

func lessonInput(number int) ItemInput {
	return ItemInput{Number: Some(number), Title: Some(fmt.Sprintf("درس %d", number)), RecordedAt: Some("2026-12-14")}
}

func (f *fixture) wantField(err error, field, code string) {
	f.Helper()
	var got *FieldError
	if !errors.As(err, &got) || got.Field != field || got.Code != code {
		f.Fatalf("error = %v, want %s %s", err, field, code)
	}
}

func (f *fixture) want(err, target error) {
	f.Helper()
	if !errors.Is(err, target) {
		f.Fatalf("error = %v, want %v", err, target)
	}
}

func (f *fixture) must(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

// audits returns the actions recorded for one target, oldest first, and checks
// that each names the admin.
func (f *fixture) audits(targetID string) []string {
	f.Helper()
	rows, err := f.pool.Query(f.ctx, `SELECT action, actor_account_id::text, module::text, correlation_id FROM audit_events
		WHERE target_id = $1 ORDER BY occurred_at, target_revision`, targetID)
	f.must(err)
	defer rows.Close()
	var actions []string
	for rows.Next() {
		var action, actor, module, correlation string
		f.must(rows.Scan(&action, &actor, &module, &correlation))
		if (actor != f.actor.AccountID && actor != f.second.AccountID) || module != "CONTENT" || correlation != "test-request" {
			f.Fatalf("audit %s is recorded under actor %q, module %q, request %q", action, actor, module, correlation)
		}
		actions = append(actions, action)
	}
	return actions
}

func (f *fixture) wantAudits(targetID string, want ...string) {
	f.Helper()
	if got := f.audits(targetID); !reflect.DeepEqual(got, want) {
		f.Fatalf("audit events = %v, want %v", got, want)
	}
}

func (f *fixture) retired(versionID string) bool {
	f.Helper()
	var retired bool
	f.must(f.pool.QueryRow(f.ctx, `SELECT ma.retired_at IS NOT NULL FROM media_assets ma JOIN media_asset_versions v ON v.logical_asset_id = ma.id
		WHERE v.id = $1::uuid`, versionID).Scan(&retired))
	return retired
}

// FR-001, FR-002, BR-C1, BR-C2: both lists are created, renamed, ordered and
// deleted the same way, and nothing in use is deleted.
func TestVocabularies(t *testing.T) {
	f := newFixture(t)
	for _, v := range []Vocabulary{Categories, ItemTypes} {
		t.Run(v.table, func(t *testing.T) {
			f.T = t
			before, err := f.service.ListTerms(f.ctx, v)
			f.must(err)
			create := func(name string) Term {
				term, err := f.service.CreateTerm(f.ctx, f.actor, v, TermInput{Name: Some(name)})
				f.must(err)
				return term
			}
			first, second := create("عِلْمٌ أوّل"), create("علم أول")
			if first.Slug != "علم-أول" || second.Slug != "علم-أول-2" {
				t.Fatalf("slugs = %q, %q", first.Slug, second.Slug)
			}
			_, err = f.service.CreateTerm(f.ctx, f.actor, v, TermInput{Name: Some("  ")})
			f.wantField(err, "name", CodeRequired)
			_, err = f.service.CreateTerm(f.ctx, f.actor, v, TermInput{Name: Some("ثالث"), Slug: Some("علم أول")})
			f.wantField(err, "slug", CodeSlugTaken)

			renamed, err := f.service.UpdateTerm(f.ctx, f.second, v, first.ID, first.Version, TermInput{Name: Some("الاسم الجديد")})
			f.must(err)
			if renamed.Name != "الاسم الجديد" || renamed.Slug != first.Slug || renamed.Version != 2 {
				t.Fatalf("renamed = %+v", renamed)
			}
			_, err = f.service.UpdateTerm(f.ctx, f.actor, v, first.ID, first.Version, TermInput{Name: Some("متأخر")})
			f.want(err, ErrEditConflict)

			order := []string{second.ID, first.ID}
			for _, term := range before {
				order = append(order, term.ID)
			}
			ordered, err := f.service.OrderTerms(f.ctx, f.actor, v, order)
			f.must(err)
			if ordered[0].ID != second.ID || ordered[1].ID != first.ID {
				t.Fatalf("order = %+v", ordered)
			}
			_, err = f.service.OrderTerms(f.ctx, f.actor, v, order[:1])
			f.want(err, ErrEditConflict)

			f.must(f.service.DeleteTerm(f.ctx, f.actor, v, second.ID, second.Version))
			f.want(f.service.DeleteTerm(f.ctx, f.actor, v, second.ID, second.Version), ErrNotFound)
			f.wantAudits(first.ID, v.action+"_CREATED", v.action+"_UPDATED")
			f.wantAudits(second.ID, v.action+"_CREATED", v.action+"_DELETED")
		})
	}
}

func TestCategoryInUseIsNotDeleted(t *testing.T) {
	f := newFixture(t)
	category := f.category("فقه")
	series := f.series("سلسلة", category)
	check := func(live, deleted int) {
		t.Helper()
		terms, err := f.service.ListTerms(f.ctx, Categories)
		f.must(err)
		if terms[0].UsageCount != live || terms[0].DeletedUsageCount != deleted {
			t.Fatalf("usage = %d live, %d deleted", terms[0].UsageCount, terms[0].DeletedUsageCount)
		}
		var inUse *InUseError
		if err := f.service.DeleteTerm(f.ctx, f.actor, Categories, category.ID, 1); !errors.As(err, &inUse) || inUse.Count != 1 {
			t.Fatalf("deleting a used category: %v", err)
		}
	}
	check(1, 0)
	// A deleted series can still come back, so its علم stays too.
	f.must(f.service.DeleteSeries(f.ctx, f.actor, series.ID, series.Version))
	check(0, 1)
}

// Spec 006: a علم that only questions use looks unused in the content, and
// deleting it would end in an error of the database.
func TestCategoryOfAQuestionIsNotDeleted(t *testing.T) {
	f := newFixture(t)
	category := f.category("فقه")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO questions (request_id, code, track_hash, email, body, category_id, channel)
		VALUES (gen_random_uuid(), 'Q-7K3M9', sha256('x'), 'asker@example.com', 'سؤال تجريبي عن شيء', $1::uuid, 'email')`, category.ID); err != nil {
		t.Fatal(err)
	}
	terms, err := f.service.ListTerms(f.ctx, Categories)
	f.must(err)
	if terms[0].UsageCount != 1 || terms[0].DeletedUsageCount != 0 {
		t.Fatalf("usage = %d live, %d deleted, want the question", terms[0].UsageCount, terms[0].DeletedUsageCount)
	}
	var inUse *InUseError
	if err := f.service.DeleteTerm(f.ctx, f.actor, Categories, category.ID, 1); !errors.As(err, &inUse) || inUse.Count != 1 {
		t.Fatalf("deleting the علم of a question: %v", err)
	}
	if _, err := f.pool.Exec(f.ctx, `DELETE FROM questions`); err != nil {
		t.Fatal(err)
	}
	f.must(f.service.DeleteTerm(f.ctx, f.actor, Categories, category.ID, 1))
}

// FR-003, FR-010, FR-019: create, edit and publish a series.
func TestSeriesLifecycle(t *testing.T) {
	f := newFixture(t)
	category := f.category("فقه")
	series := f.series("شَرح متن أبي شجاع", category)
	if series.Slug != "شرح-متن-أبي-شجاع" || series.State != StateDraft || series.Status != "ongoing" || series.AwardType != "none" ||
		series.PublishedAt != nil || series.CategoryName != "فقه" {
		t.Fatalf("new series = %+v", series)
	}
	for _, bad := range []struct {
		input       SeriesInput
		field, code string
	}{
		{SeriesInput{CategoryID: Some(category.ID)}, "title", CodeRequired},
		{SeriesInput{Title: Some("x")}, "category_id", CodeRequired},
		{SeriesInput{Title: Some("x"), CategoryID: Some("nope")}, "category_id", CodeInvalid},
		{SeriesInput{Title: Some("x"), CategoryID: Some(uuid.NewString())}, "category_id", CodeUnknown},
		{SeriesInput{Title: Some("x"), CategoryID: Some(category.ID), Status: Some("paused")}, "status", CodeInvalid},
		{SeriesInput{Title: Some("x"), CategoryID: Some(category.ID), AwardType: Some("medal")}, "award_type", CodeInvalid},
		{SeriesInput{Title: Some("x"), CategoryID: Some(category.ID), Slug: Some(series.Slug)}, "slug", CodeSlugTaken},
	} {
		_, err := f.service.CreateSeries(f.ctx, f.actor, bad.input)
		f.wantField(err, bad.field, bad.code)
	}

	edited, err := f.service.UpdateSeries(f.ctx, f.second, series.ID, series.Version, SeriesInput{
		Title: Some("عنوان آخر"), Status: Some("completed"), AwardType: Some("ijazah"), Description: Some("[وصف]"),
	})
	f.must(err)
	if edited.Title != "عنوان آخر" || edited.Slug != series.Slug || edited.Status != "completed" || edited.AwardType != "ijazah" || edited.Version != 2 {
		t.Fatalf("edited series = %+v", edited)
	}
	_, err = f.service.UpdateSeries(f.ctx, f.actor, series.ID, series.Version, SeriesInput{Title: Some("كتابة فوق")})
	f.want(err, ErrEditConflict)

	_, err = f.service.SetSeriesState(f.ctx, f.actor, series.ID, 2, StateHidden)
	f.want(err, ErrStateTransition)
	published, err := f.service.SetSeriesState(f.ctx, f.actor, series.ID, 2, StatePublished)
	f.must(err)
	if published.PublishedAt == nil {
		t.Fatal("publishing did not record the date")
	}
	_, err = f.service.SetSeriesState(f.ctx, f.actor, series.ID, 3, StateDraft)
	f.want(err, ErrStateTransition)
	hidden, err := f.service.SetSeriesState(f.ctx, f.actor, series.ID, 3, StateHidden)
	f.must(err)
	if value(hidden.HiddenReason) != HiddenManual {
		t.Fatalf("hidden reason = %v", hidden.HiddenReason)
	}
	again, err := f.service.SetSeriesState(f.ctx, f.actor, series.ID, 4, StatePublished)
	f.must(err)
	if again.HiddenReason != nil || !again.PublishedAt.Equal(*published.PublishedAt) {
		t.Fatalf("published again = %+v", again)
	}
	f.wantAudits(series.ID, "SERIES_CREATED", "SERIES_UPDATED", "SERIES_PUBLISHED", "SERIES_HIDDEN", "SERIES_PUBLISHED")

	other := f.series("مئة% كاملة", category)
	found, err := f.service.ListSeries(f.ctx, SeriesFilter{Query: "%"})
	f.must(err)
	if len(found) != 1 || found[0].ID != other.ID {
		t.Fatalf("searching for %% found %d series", len(found))
	}
	if found, _ = f.service.ListSeries(f.ctx, SeriesFilter{State: "published", CategoryID: category.ID}); len(found) != 1 || found[0].ID != series.ID {
		t.Fatalf("published series = %+v", found)
	}
}

// FR-004, FR-006, FR-015, BR-C3, BR-C9: the milestone's lesson flow.
func TestLessonWithAudio(t *testing.T) {
	f := newFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	lesson := f.lesson(series, 3)
	f.lesson(series, 1)

	_, err := f.service.CreateLesson(f.ctx, f.actor, series.ID, lessonInput(3))
	f.wantField(err, "number", CodeNumberTaken)
	for _, bad := range []struct {
		change      func(*ItemInput)
		field, code string
	}{
		{func(i *ItemInput) { i.Number = Optional[int]{} }, "number", CodeRequired},
		{func(i *ItemInput) { i.Number = Some(-1) }, "number", CodeInvalid},
		{func(i *ItemInput) { i.RecordedAt = Some("14/12/2026") }, "recorded_at", CodeInvalid},
		{func(i *ItemInput) { i.RecordedAt = Optional[string]{} }, "recorded_at", CodeRequired},
		{func(i *ItemInput) { i.Slug = Some("x") }, "slug", CodeInvalid},
		{func(i *ItemInput) { i.CategoryID = Some(uuid.NewString()) }, "category_id", CodeInvalid},
	} {
		input := lessonInput(9)
		bad.change(&input)
		_, err := f.service.CreateLesson(f.ctx, f.actor, series.ID, input)
		f.wantField(err, bad.field, bad.code)
	}

	_, err = f.service.SetItemState(f.ctx, f.actor, lesson.ID, 1, StatePublished)
	f.want(err, ErrNoPlayableMedia)

	// Only a finished, unused MP3 can be attached.
	for _, id := range []string{f.file("DOCUMENT"), uuid.NewString(), "nope"} {
		_, err = f.service.UpdateItem(f.ctx, f.actor, lesson.ID, 1, ItemInput{AudioAssetID: Some(id)})
		f.wantField(err, "audio_asset_id", CodeFileNotReady)
	}
	audio := f.file("AUDIO")
	withAudio, err := f.service.UpdateItem(f.ctx, f.second, lesson.ID, 1, ItemInput{AudioAssetID: Some(audio)})
	f.must(err)
	if withAudio.DurationSec == nil || *withAudio.DurationSec != 183 || withAudio.Audio == nil || value(withAudio.Audio.Filename) != "file.mp3" || withAudio.Audio.URL == nil {
		t.Fatalf("lesson with audio = %+v", withAudio)
	}
	_, err = f.service.CreateLesson(f.ctx, f.actor, series.ID, func() ItemInput { i := lessonInput(4); i.AudioAssetID = Some(audio); return i }())
	f.wantField(err, "audio_asset_id", CodeFileNotReady)

	published, err := f.service.SetItemState(f.ctx, f.actor, lesson.ID, 2, StatePublished)
	f.must(err)
	// The last playable medium of a published lesson cannot be taken away.
	_, err = f.service.UpdateItem(f.ctx, f.actor, lesson.ID, published.Version, ItemInput{AudioAssetID: None[string]()})
	f.want(err, ErrNoPlayableMedia)
	if f.retired(audio) {
		t.Fatal("a refused edit retired the audio")
	}
	replacement := f.file("AUDIO")
	replaced, err := f.service.UpdateItem(f.ctx, f.actor, lesson.ID, published.Version, ItemInput{AudioAssetID: Some(replacement)})
	f.must(err)
	if replaced.Audio.AssetID != replacement || !f.retired(audio) || f.retired(replacement) {
		t.Fatal("replacing the audio did not retire exactly the old file")
	}
	_, err = f.service.UpdateItem(f.ctx, f.actor, lesson.ID, 1, ItemInput{Title: Some("كتابة فوق")})
	f.want(err, ErrEditConflict)

	f.wantAudits(lesson.ID, "LESSON_CREATED", "LESSON_UPDATED", "LESSON_PUBLISHED", "LESSON_UPDATED")
	f.wantAudits(audio, "ASSET_ATTACHED")

	loaded, err := f.service.GetSeries(f.ctx, series.ID)
	f.must(err)
	if loaded.LessonCount != 2 || loaded.PublishedLessonCount != 1 || *loaded.Lessons[0].Number != 1 || *loaded.Lessons[1].Number != 3 ||
		value(loaded.LastLessonOn) != "2026-12-14" {
		t.Fatalf("series = %+v", loaded)
	}
}

// Two admins adding the same number at once: one is refused, not both stored.
func TestConcurrentLessonNumbers(t *testing.T) {
	f := newFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	results := make(chan error, 8)
	for range cap(results) {
		go func() {
			_, err := f.service.CreateLesson(f.ctx, f.actor, series.ID, lessonInput(1))
			results <- err
		}()
	}
	created := 0
	for range cap(results) {
		if err := <-results; err == nil {
			created++
		} else {
			f.wantField(err, "number", CodeNumberTaken)
		}
	}
	if created != 1 {
		t.Fatalf("%d lessons were stored under one number", created)
	}
}

// BR-C4, FR-007: a YouTube link or no video. Our film comes by itself when it is
// ready (spec 005), so choosing it without one is refused.
func TestVideoSource(t *testing.T) {
	f := newFixture(t)
	lesson := f.lesson(f.series("سلسلة", f.category("فقه")), 1)
	update := func(version int, input ItemInput) (Item, error) {
		return f.service.UpdateItem(f.ctx, f.actor, lesson.ID, version, input)
	}
	_, err := update(1, ItemInput{VideoSource: Some("youtube")})
	f.wantField(err, "youtube_url", CodeRequired)
	_, err = update(1, ItemInput{VideoSource: Some("youtube"), YouTubeURL: Some("https://example.com/watch?v=dQw4w9WgXcQ")})
	f.wantField(err, "youtube_url", CodeNotYouTube)
	_, err = update(1, ItemInput{VideoSource: Some("r2")})
	f.wantField(err, "video_source", CodeOwnVideoNotReady)

	item, err := update(1, ItemInput{VideoSource: Some("youtube"), YouTubeURL: Some("https://youtu.be/dQw4w9WgXcQ?t=4")})
	f.must(err)
	if value(item.YouTubeVideoID) != "dQw4w9WgXcQ" || item.YouTubeURL == nil {
		t.Fatalf("lesson = %+v", item)
	}
	item, err = update(2, ItemInput{Title: Some("عنوان"), YouTubeURL: Some(*item.YouTubeURL)})
	f.must(err)
	if value(item.YouTubeVideoID) != "dQw4w9WgXcQ" {
		t.Fatal("saving the stored link lost the video")
	}
	if _, err = f.service.SetItemState(f.ctx, f.actor, lesson.ID, 3, StatePublished); err != nil {
		t.Fatalf("publishing with a video alone: %v", err)
	}
	_, err = update(4, ItemInput{VideoSource: Some("none")})
	f.want(err, ErrNoPlayableMedia)
	item, err = update(4, ItemInput{VideoSource: Some("none"), AudioAssetID: Some(f.file("AUDIO"))})
	f.must(err)
	if item.YouTubeVideoID != nil || item.YouTubeURL != nil {
		t.Fatal("choosing no video kept the link")
	}
}

// FR-012: ordered PDF attachments.
func TestAttachments(t *testing.T) {
	f := newFixture(t)
	lesson := f.lesson(f.series("سلسلة", f.category("فقه")), 1)
	add := func(asset, title string) (Item, error) {
		return f.service.AddAttachment(f.ctx, f.actor, lesson.ID, AttachmentInput{AssetID: Some(asset), Title: Some(title)})
	}
	_, err := add(f.file("AUDIO"), "صوت")
	f.wantField(err, "asset_id", CodeFileNotReady)
	pdf := f.file("DOCUMENT")
	_, err = add(pdf, " ")
	f.wantField(err, "title", CodeRequired)
	_, err = add(pdf, "الملزمة")
	f.must(err)
	item, err := add(f.file("DOCUMENT"), "التشجير")
	f.must(err)
	first, second := item.Attachments[0], item.Attachments[1]
	if first.Title != "الملزمة" || first.File == nil || first.File.AssetID != pdf {
		t.Fatalf("attachments = %+v", item.Attachments)
	}
	item, err = f.service.OrderAttachments(f.ctx, f.actor, lesson.ID, []string{second.ID, first.ID})
	f.must(err)
	if item.Attachments[0].ID != second.ID {
		t.Fatal("the order was not kept")
	}
	_, err = f.service.OrderAttachments(f.ctx, f.actor, lesson.ID, []string{second.ID})
	f.want(err, ErrEditConflict)
	item, err = f.service.RenameAttachment(f.ctx, f.actor, first.ID, first.Version, AttachmentInput{Title: Some("ملزمة الدرس")})
	f.must(err)
	if item.Attachments[1].Title != "ملزمة الدرس" {
		t.Fatalf("attachments = %+v", item.Attachments)
	}
	f.want(f.service.RemoveAttachment(f.ctx, f.actor, first.ID, first.Version), ErrEditConflict)
	f.must(f.service.RemoveAttachment(f.ctx, f.actor, first.ID, 2))
	if !f.retired(pdf) {
		t.Fatal("removing the attachment kept its file in use")
	}
	f.wantAudits(first.ID, "ATTACHMENT_CREATED", "ATTACHMENT_UPDATED", "ATTACHMENT_DELETED")
}

// FR-003, FR-013: the cover is an image and the matn a PDF.
func TestSeriesFiles(t *testing.T) {
	f := newFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	cover, matn := f.file("IMAGE"), f.file("DOCUMENT")
	_, err := f.service.UpdateSeries(f.ctx, f.actor, series.ID, 1, SeriesInput{CoverAssetID: Some(matn)})
	f.wantField(err, "cover_asset_id", CodeFileNotReady)
	updated, err := f.service.UpdateSeries(f.ctx, f.actor, series.ID, 1, SeriesInput{CoverAssetID: Some(cover), MatnAssetID: Some(matn)})
	f.must(err)
	if updated.Cover == nil || updated.Matn == nil || updated.Cover.AssetID != cover || updated.Matn.AssetID != matn {
		t.Fatalf("series files = %+v, %+v", updated.Cover, updated.Matn)
	}
	updated, err = f.service.UpdateSeries(f.ctx, f.actor, series.ID, 2, SeriesInput{CoverAssetID: None[string]()})
	f.must(err)
	if updated.Cover != nil || updated.Matn == nil || !f.retired(cover) || f.retired(matn) {
		t.Fatal("removing the cover touched the wrong file")
	}
}

func TestSwapLessons(t *testing.T) {
	f := newFixture(t)
	category := f.category("فقه")
	series := f.series("سلسلة", category)
	one, two := f.lesson(series, 1), f.lesson(series, 2)
	swapped, err := f.service.SwapLessons(f.ctx, f.actor, series.ID, VersionedID{one.ID, 1}, VersionedID{two.ID, 1})
	f.must(err)
	if swapped.Lessons[0].ID != two.ID || swapped.Lessons[1].ID != one.ID {
		t.Fatal("the numbers were not swapped")
	}
	_, err = f.service.SwapLessons(f.ctx, f.actor, series.ID, VersionedID{one.ID, 1}, VersionedID{two.ID, 2})
	f.want(err, ErrEditConflict)
	other := f.lesson(f.series("أخرى", category), 7)
	_, err = f.service.SwapLessons(f.ctx, f.actor, series.ID, VersionedID{one.ID, 2}, VersionedID{other.ID, 1})
	f.want(err, ErrNotFound)
	f.wantAudits(one.ID, "LESSON_CREATED", "LESSON_UPDATED")
}

// BR-G5, FR-009: a deleted series takes its lessons along and brings exactly
// those back.
func TestDeleteAndRestore(t *testing.T) {
	f := newFixture(t)
	category := f.category("فقه")
	series := f.series("سلسلة", category)
	early, kept := f.lesson(series, 1), f.lesson(series, 2)
	f.must(f.service.DeleteItem(f.ctx, f.actor, early.ID, 1))
	f.must(f.service.DeleteSeries(f.ctx, f.second, series.ID, 1))
	_, err := f.service.GetSeries(f.ctx, series.ID)
	f.want(err, ErrNotFound)
	_, err = f.service.GetItem(f.ctx, kept.ID)
	f.want(err, ErrNotFound)

	trash, err := f.service.ListTrash(f.ctx)
	f.must(err)
	if len(trash) != 1 || trash[0].Kind != "series" || trash[0].LessonCount != 1 || trash[0].DaysLeft != 30 || trash[0].DeletedByName != "second" {
		t.Fatalf("trash = %+v", trash)
	}
	_, err = f.service.RestoreItem(f.ctx, f.actor, early.ID, 2)
	f.want(err, ErrSeriesDeleted)

	// The address was taken meanwhile, so the restored series gets a free one.
	f.series("سلسلة", category)
	_, err = f.service.RestoreSeries(f.ctx, f.actor, series.ID, 1)
	f.want(err, ErrEditConflict)
	restored, err := f.service.RestoreSeries(f.ctx, f.actor, series.ID, 2)
	f.must(err)
	if restored.Slug != "سلسلة-2" || len(restored.Lessons) != 1 || restored.Lessons[0].ID != kept.ID {
		t.Fatalf("restored = %+v", restored)
	}
	taken := f.lesson(series, 1)
	_, err = f.service.RestoreItem(f.ctx, f.actor, early.ID, 2)
	f.wantField(err, "number", CodeNumberTaken)
	f.must(f.service.DeleteItem(f.ctx, f.actor, taken.ID, 1))
	_, err = f.service.RestoreItem(f.ctx, f.actor, early.ID, 2)
	f.must(err)
	f.wantAudits(series.ID, "SERIES_CREATED", "SERIES_DELETED", "SERIES_RESTORED")
	f.wantAudits(early.ID, "LESSON_CREATED", "LESSON_DELETED", "LESSON_RESTORED")
}

type deletedObjects struct {
	public, private []string
	fail            error
	// broken is the one private object whose deletion fails.
	broken string
}

func (d *deletedObjects) DeletePublicObject(_ context.Context, key string) error {
	if d.fail != nil {
		return d.fail
	}
	d.public = append(d.public, key)
	return nil
}

func (d *deletedObjects) DeletePublicFolders(_ context.Context, folders ...string) ([]string, error) {
	if d.fail != nil {
		return nil, d.fail
	}
	d.public = append(d.public, folders...)
	return folders, nil
}

func (d *deletedObjects) DeletePrefix(_ context.Context, prefix string) error {
	d.private = append(d.private, prefix)
	return d.fail
}

func (d *deletedObjects) DeleteMultipartObject(_ context.Context, key, _ string) error {
	if d.broken != "" && strings.Contains(key, d.broken) {
		return errors.New("this object cannot be deleted")
	}
	d.private = append(d.private, key)
	return nil
}

// FR-009: after 30 days the rows go, and both copies of their files with them.
func TestPurge(t *testing.T) {
	f := newFixture(t)
	category := f.category("فقه")
	series := f.series("سلسلة", category)
	lesson := f.lesson(series, 1)
	_, err := f.service.UpdateItem(f.ctx, f.actor, lesson.ID, 1, ItemInput{AudioAssetID: Some(f.file("AUDIO"))})
	f.must(err)
	_, err = f.service.AddAttachment(f.ctx, f.actor, lesson.ID, AttachmentInput{AssetID: Some(f.file("DOCUMENT")), Title: Some("ملزمة")})
	f.must(err)
	_, err = f.service.UpdateSeries(f.ctx, f.actor, series.ID, 1, SeriesInput{CoverAssetID: Some(f.file("IMAGE"))})
	f.must(err)
	live := f.series("باقية", category)
	liveCover := f.file("IMAGE")
	_, err = f.service.UpdateSeries(f.ctx, f.actor, live.ID, 1, SeriesInput{CoverAssetID: Some(liveCover)})
	f.must(err)
	f.must(f.service.DeleteSeries(f.ctx, f.actor, series.ID, 2))

	real := time.Now
	store := &deletedObjects{}
	f.service.now = func() time.Time { return real().Add(RestoreWindow - time.Hour) }
	result, err := f.service.Purge(f.ctx, store)
	f.must(err)
	if result != (PurgeResult{}) || len(store.public) != 0 {
		t.Fatalf("a purge inside the window removed %+v", result)
	}
	f.service.now = func() time.Time { return real().Add(RestoreWindow + time.Hour) }
	if trash, _ := f.service.ListTrash(f.ctx); len(trash) != 0 {
		t.Fatalf("expired content is still offered: %+v", trash)
	}
	_, err = f.service.RestoreSeries(f.ctx, f.actor, series.ID, 3)
	f.want(err, ErrNotFound)

	// A storage failure leaves the files for the next run.
	result, err = f.service.Purge(f.ctx, &deletedObjects{fail: errors.New("storage is down")})
	if err == nil || result.Series != 1 || result.Items != 1 || result.Files != 0 {
		t.Fatalf("purge with storage down = %+v, %v", result, err)
	}
	result, err = f.service.Purge(f.ctx, store)
	f.must(err)
	if result.Files != 3 || len(store.public) != 3 || len(store.private) != 3 {
		t.Fatalf("purge = %+v, deleted %v and %v", result, store.public, store.private)
	}
	if f.retired(liveCover) {
		t.Fatal("the purge retired the cover of a live series")
	}
	if result, err = f.service.Purge(f.ctx, store); err != nil || result.Files != 0 {
		t.Fatalf("a second purge did work again: %+v, %v", result, err)
	}
	f.must(f.service.DeleteSeries(f.ctx, f.actor, live.ID, 2))
}

// clearedEdge is Cloudflare's part of a purge.
type clearedEdge struct {
	addresses []string
	fail      error
}

func (e *clearedEdge) Clear(_ context.Context, address string) error {
	e.addresses = append(e.addresses, address)
	return e.fail
}

func (e *clearedEdge) ClearFolders(_ context.Context, addresses ...string) error {
	e.addresses = append(e.addresses, addresses...)
	return e.fail
}

func (d *deletedObjects) PublicURL(key string) string { return "https://media.example/" + key }

// 009, FR-032 and FR-034: a deleted file is finished only when its stored copies
// are cleared too, a failure is repeated by the next run, and hiding clears nothing.
func TestPurgeClearsTheStoredCopies(t *testing.T) {
	f := newFixture(t)
	item := f.lesson(f.series("سلسلة", f.category("فقه")), 1)
	audio := f.file("AUDIO")
	_, err := f.service.UpdateItem(f.ctx, f.actor, item.ID, 1, ItemInput{AudioAssetID: Some(audio)})
	f.must(err)
	_, err = f.service.SetItemState(f.ctx, f.actor, item.ID, 2, StatePublished)
	f.must(err)
	_, err = f.service.SetItemState(f.ctx, f.actor, item.ID, 3, StateHidden)
	f.must(err)
	files, edge := &deletedObjects{}, &clearedEdge{fail: errors.New("Cloudflare is down")}
	store := edgecache.NewStore(files, edge)
	real := time.Now
	later := func() time.Time { return real().Add(RestoreWindow + time.Hour) }
	f.service.now = later
	if result, err := f.service.Purge(f.ctx, store); err != nil || result.Files != 0 || len(edge.addresses) != 0 {
		t.Fatalf("hiding cleared %v: %+v, %v", edge.addresses, result, err)
	}

	f.service.now = real
	f.must(f.service.DeleteItem(f.ctx, f.actor, item.ID, 4))
	f.service.now = later
	finished := func() bool {
		var done bool
		f.must(f.pool.QueryRow(f.ctx, `
			SELECT ma.files_deleted_at IS NOT NULL FROM media_assets ma
			  JOIN media_asset_versions v ON v.logical_asset_id = ma.id WHERE v.id = $1::uuid`, audio).Scan(&done))
		return done
	}
	if result, err := f.service.Purge(f.ctx, store); err == nil || result.Files != 0 || finished() {
		t.Fatalf("a purge without Cloudflare = %+v, %v, finished: %v", result, err, finished())
	}
	if len(files.public) != 1 || len(files.private) != 0 {
		t.Fatalf("deleted %v and %v before the copies were cleared", files.public, files.private)
	}
	edge.fail = nil
	if result, err := f.service.Purge(f.ctx, store); err != nil || result.Files != 1 || !finished() {
		t.Fatalf("the next purge = %+v, %v, finished: %v", result, err, finished())
	}
	want := "https://media.example/" + files.public[0]
	if len(edge.addresses) != 2 || edge.addresses[0] != want || edge.addresses[1] != want {
		t.Fatalf("cleared %v, want %s in both runs", edge.addresses, want)
	}
	if result, err := f.service.Purge(f.ctx, store); err != nil || result.Files != 0 || len(edge.addresses) != 2 {
		t.Fatalf("a finished file was cleared again: %+v, %v", result, err)
	}
}

// FR-015: a finished file nobody saved is removed too, 30 days after upload.
func TestPurgeRemovesUnattachedFiles(t *testing.T) {
	f := newFixture(t)
	f.file("AUDIO")
	store := &deletedObjects{}
	result, err := f.service.Purge(f.ctx, store)
	f.must(err)
	if result.Files != 0 {
		t.Fatal("a fresh upload was purged")
	}
	real := time.Now
	f.service.now = func() time.Time { return real().Add(RestoreWindow + time.Hour) }
	result, err = f.service.Purge(f.ctx, store)
	f.must(err)
	if result.Files != 1 {
		t.Fatalf("purge = %+v", result)
	}
}

// A file that failed its check can never be attached, so its bytes go too; one
// that is still being checked stays.
func TestPurgeRemovesFailedUploads(t *testing.T) {
	f := newFixture(t)
	inState := func(state string) string {
		id := uuid.NewString()
		if _, err := f.pool.Exec(f.ctx, `
			WITH asset AS (INSERT INTO media_assets (kind, owner_account_id, visibility) VALUES ('AUDIO', $2::uuid, 'PUBLIC') RETURNING id)
			INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version, content_type, size_bytes)
			SELECT $1::uuid, asset.id, 'AUDIO', $3::media_asset_version_state, 'quarantine/x/' || $1 || '/source', 'version:' || $1, 'audio/mpeg', 1000 FROM asset
		`, id, f.actor.AccountID, state); err != nil {
			t.Fatalf("storing a file in %s: %v", state, err)
		}
		return id
	}
	failed := []string{inState("SCAN_FAILED"), inState("SCAN_ERROR"), inState("PROCESS_FAILED")}
	checking := inState("QUARANTINED")
	store := &deletedObjects{}
	result, err := f.service.Purge(f.ctx, store)
	f.must(err)
	if result.Files != 0 {
		t.Fatal("a fresh failure was purged before anyone could retry it")
	}
	real := time.Now
	f.service.now = func() time.Time { return real().Add(RestoreWindow + time.Hour) }
	result, err = f.service.Purge(f.ctx, store)
	f.must(err)
	if result.Files != len(failed) || len(store.private) != len(failed) || f.retired(checking) {
		t.Fatalf("purge = %+v, deleted %v, the file being checked retired: %v", result, store.private, f.retired(checking))
	}
}

// One object that cannot be deleted does not keep the others.
func TestPurgeGoesOnAfterAStorageFailure(t *testing.T) {
	f := newFixture(t)
	first := f.file("AUDIO")
	f.file("DOCUMENT")
	f.file("IMAGE")
	real := time.Now
	f.service.now = func() time.Time { return real().Add(RestoreWindow + time.Hour) }
	store := &deletedObjects{broken: first}
	result, err := f.service.Purge(f.ctx, store)
	if err == nil || result.Files != 2 {
		t.Fatalf("purge with one broken object = %+v, %v; want the other 2 files and the error", result, err)
	}
	store.broken = ""
	if result, err = f.service.Purge(f.ctx, store); err != nil || result.Files != 1 {
		t.Fatalf("the next purge = %+v, %v; want the file left behind", result, err)
	}
}

// FR-005, BR-C1, BR-C2: standalone items.
func TestStandaloneItems(t *testing.T) {
	f := newFixture(t)
	category, other := f.category("فقه"), f.category("عقيدة")
	types, err := f.service.ListTerms(f.ctx, ItemTypes)
	f.must(err)
	if len(types) != 3 || types[0].Name != "محاضرة" || types[1].Name != "موعظة" || types[2].Name != "خطبة" {
		t.Fatalf("default types = %+v", types)
	}
	input := func(itemType, category Term, date string) ItemInput {
		return ItemInput{ItemTypeID: Some(itemType.ID), CategoryID: Some(category.ID), Title: Some("[عنوان]"), RecordedAt: Some(date)}
	}
	for field, change := range map[string]func(*ItemInput){
		"item_type_id": func(i *ItemInput) { i.ItemTypeID = Optional[string]{} },
		"category_id":  func(i *ItemInput) { i.CategoryID = Optional[string]{} },
	} {
		bad := input(types[0], category, "2026-12-01")
		change(&bad)
		_, err := f.service.CreateStandalone(f.ctx, f.actor, bad)
		f.wantField(err, field, CodeRequired)
	}
	bad := input(types[0], category, "2026-12-01")
	bad.Number = Some(4)
	_, err = f.service.CreateStandalone(f.ctx, f.actor, bad)
	f.wantField(err, "number", CodeInvalid)

	create := func(itemType, category Term, date string) Item {
		item, err := f.service.CreateStandalone(f.ctx, f.actor, input(itemType, category, date))
		f.must(err)
		return item
	}
	old, newest, middle := create(types[0], category, "2025-01-01"), create(types[2], other, "2026-12-20"), create(types[2], category, "2026-06-01")
	if value(old.Slug) != "عنوان" || value(newest.Slug) != "عنوان-2" || old.Number != nil {
		t.Fatalf("items = %+v, %+v", old, newest)
	}
	list := func(filter ItemFilter) []string {
		items, total, err := f.service.ListStandalone(f.ctx, filter)
		f.must(err)
		if total != len(items) {
			t.Fatalf("total = %d for %d items", total, len(items))
		}
		ids := []string{}
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		return ids
	}
	if got := list(ItemFilter{}); !slices.Equal(got, []string{newest.ID, middle.ID, old.ID}) {
		t.Fatalf("newest first = %v", got)
	}
	if got := list(ItemFilter{ItemTypeID: types[2].ID, CategoryID: category.ID}); !slices.Equal(got, []string{middle.ID}) {
		t.Fatalf("filtered = %v", got)
	}
	if got := list(ItemFilter{State: "published"}); len(got) != 0 {
		t.Fatalf("published = %v", got)
	}
	var inUse *InUseError
	if err := f.service.DeleteTerm(f.ctx, f.actor, ItemTypes, types[2].ID, types[2].Version); !errors.As(err, &inUse) || inUse.Count != 2 {
		t.Fatalf("deleting a used type: %v", err)
	}
	_, err = f.service.SetItemState(f.ctx, f.actor, old.ID, 1, StatePublished)
	f.want(err, ErrNoPlayableMedia)
	edited, err := f.service.UpdateItem(f.ctx, f.actor, old.ID, 1, ItemInput{CategoryID: Some(other.ID), Slug: Some("عنوان مختار")})
	f.must(err)
	if value(edited.CategoryName) != "عقيدة" || value(edited.Slug) != "عنوان-مختار" {
		t.Fatalf("edited = %+v", edited)
	}
	f.must(f.service.DeleteItem(f.ctx, f.actor, old.ID, 2))
	if trash, _ := f.service.ListTrash(f.ctx); len(trash) != 1 || trash[0].Kind != "item" {
		t.Fatalf("trash = %+v", trash)
	}
	f.wantAudits(old.ID, "ITEM_CREATED", "ITEM_UPDATED", "ITEM_DELETED")
}

func TestOptionalKeepsNullApartFromAbsent(t *testing.T) {
	var input ItemInput
	if err := json.Unmarshal([]byte(`{"audio_asset_id":null,"title":"x"}`), &input); err != nil {
		t.Fatal(err)
	}
	if !input.AudioAssetID.Null || !input.AudioAssetID.Set || input.Number.Set || input.Title.Value != "x" || input.Title.Null {
		t.Fatalf("input = %+v", input)
	}
}
