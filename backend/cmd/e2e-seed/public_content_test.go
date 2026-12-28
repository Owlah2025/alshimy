package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

// The public data set (spec 003, research R15): the prototype's sample content
// with files that play, seeded instead of seedContent when
// ALSHIMY_E2E_SEED=public. Test data only: the bracketed texts are the
// prototype's own, stored as if an admin had typed them (constitution VI).
//
// Beside every public record there is a draft, a hidden and a deleted one. Each
// of their texts, file names and YouTube ids starts with SECRET-, and each of
// their ids with 5ec2e7, so a test can look for both anywhere on the site.

const (
	seedEnvironmentVariable = "ALSHIMY_E2E_SEED"
	publicSeed              = "public"
	youTubeSeed             = "youtube"
)

// contentSet names the data set of this run, and refuses a value it does not
// know instead of seeding the wrong one.
func contentSet(value string) (string, error) {
	if value == "" || value == publicSeed || value == youTubeSeed {
		return value, nil
	}
	return "", fmt.Errorf("%s=%q is not a data set; leave it empty or use %q or %q", seedEnvironmentVariable, value, publicSeed, youTubeSeed)
}

func TestContentSet(t *testing.T) {
	for value, known := range map[string]bool{"": true, "public": true, "youtube": true, "Public": false, " public": false, "base": false} {
		if got, err := contentSet(value); (err == nil) != known || (known && got != value) {
			t.Errorf("contentSet(%q) = %q, %v", value, got, err)
		}
	}
}

// publicSeeder writes rows in the seeder's transaction and their files in the
// test object store. Every id is fixed, so a second run writes over the same
// objects instead of adding new ones.
type publicSeeder struct {
	ctx   context.Context
	tx    pgx.Tx
	store *storage.Client
	files int
}

func (s *publicSeeder) exec(sql string, args ...any) error {
	_, err := s.tx.Exec(s.ctx, sql, args...)
	return err
}

// testObjectStore opens the object store of the test stack. It writes, so it
// refuses any address that is not this machine.
func testObjectStore(ctx context.Context) (*storage.Client, error) {
	options := storage.Options{Region: "us-east-1", UsePathStyle: true}
	for name, into := range map[string]*string{
		"S3_ENDPOINT": &options.Endpoint, "S3_BUCKET": &options.Bucket, "S3_PUBLIC_BUCKET": &options.PublicBucket,
		"PUBLIC_MEDIA_BASE_URL": &options.PublicBaseURL, "S3_ACCESS_KEY": &options.AccessKey, "S3_SECRET_KEY": &options.SecretKey,
	} {
		if *into = os.Getenv(name); *into == "" {
			return nil, fmt.Errorf("the public data set needs %s", name)
		}
	}
	endpoint, err := url.Parse(options.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("S3_ENDPOINT: %w", err)
	}
	if host := endpoint.Hostname(); host != "localhost" && !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("the seeder writes only to an object store on this machine")
	}
	return storage.New(ctx, options)
}

// silentMP3 is a silent file of an exact length: MPEG-2 Layer III, 24 kHz, mono,
// 8 kbit/s, whose frames are 24 bytes and 24 ms each. All-zero side information
// means "no sound data", so every frame after its header is empty.
func silentMP3(seconds int) []byte {
	frame := make([]byte, 24)
	copy(frame, []byte{0xFF, 0xF3, 0x14, 0xC0})
	return bytes.Repeat(frame, (seconds*1000+23)/24)
}

func TestSilentMP3Length(t *testing.T) {
	if got := len(silentMP3(60)); got != 2500*24 {
		t.Errorf("60 seconds are %d bytes, want %d", got, 2500*24)
	}
}

// file publishes one file as the worker does: into the private bucket, then a
// server-side copy with storage.CopyToPublic. number makes its ids.
func (s *publicSeeder) file(prefix, kind, name string, body []byte, seconds *int) (string, error) {
	s.files++
	assetID := fmt.Sprintf("%s0a-0000-0000-0000-%012d", prefix, s.files)
	versionID := fmt.Sprintf("%s0f-0000-0000-0000-%012d", prefix, s.files)
	contentType, extension := "audio/mpeg", "mp3"
	switch kind {
	case "DOCUMENT":
		contentType, extension = "application/pdf", "pdf"
	case "IMAGE":
		contentType, extension = "image/png", "png"
	}
	sourceKey := "quarantine/seed/" + versionID + "/source"
	publicKey := "media/" + assetID + "/" + versionID + "." + extension
	if err := s.store.PutObject(s.ctx, sourceKey, body, contentType); err != nil {
		return "", err
	}
	identity, err := s.store.MultipartObjectIdentity(s.ctx, sourceKey)
	if err != nil {
		return "", err
	}
	if err := s.store.CopyToPublic(s.ctx, sourceKey, identity, publicKey, contentType, int64(len(body)), name); err != nil {
		return "", err
	}
	if err := s.exec(`INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ($1::uuid, $2::media_asset_kind, $3::uuid, 'PUBLIC')`,
		assetID, kind, seededAdminID); err != nil {
		return "", fmt.Errorf("asset %s: %w", name, err)
	}
	if err := s.exec(`
		INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version,
		                                  content_type, size_bytes, duration_sec, public_key, original_filename)
		VALUES ($1::uuid, $2::uuid, $3::media_asset_kind, 'READY', $4, $5, $6, $7, $8, $9, $10)`,
		versionID, assetID, kind, sourceKey, identity, contentType, len(body), seconds, publicKey, name); err != nil {
		return "", fmt.Errorf("file %s: %w", name, err)
	}
	return versionID, nil
}

func (s *publicSeeder) audio(name string, seconds int) (string, error) {
	return s.file("f11e00", "AUDIO", name, silentMP3(seconds), &seconds)
}

// seedLesson is one lesson, or one standalone item when series is empty.
type seedLesson struct {
	id, series, itemType, category, title, slug, description string
	number, seconds                                          int
	recordedAt                                               string // a date, or an SQL date expression with the word today
	youtube, audio                                           string
	state                                                    string // published, draft, hidden or deleted
}

// today is the date in Cairo, for the lessons whose dates are shown in words.
const today = `(now() AT TIME ZONE 'Africa/Cairo')::date`

func (s *publicSeeder) lesson(v seedLesson) error {
	date := "'" + v.recordedAt + "'::date"
	if v.recordedAt[0] == '(' {
		date = v.recordedAt
	}
	var series, itemType, category, slug, youtube, audio any
	source := "none"
	if v.series != "" {
		series = v.series
	} else {
		itemType, category, slug = v.itemType, v.category, v.slug
	}
	number := any(nil)
	if v.series != "" {
		number = v.number
	}
	if v.youtube != "" {
		source, youtube = "youtube", v.youtube
	}
	if v.audio != "" {
		audio = v.audio
	}
	state, deleted := v.state, v.state == "deleted"
	if deleted {
		state = "published"
	}
	if err := s.exec(`
		INSERT INTO items (id, series_id, number, item_type_id, category_id, title, slug, description, recorded_at, duration_sec,
		                   video_source, youtube_video_id, audio_asset_id, state, hidden_reason, published_at, deleted_at, deleted_by)
		VALUES ($1::uuid, $2::uuid, $3, (SELECT id FROM item_types WHERE name = $4), (SELECT id FROM categories WHERE name = $5),
		        $6, $7, $8, `+date+`, NULLIF($9, 0), $10, $11, $12::uuid, $13, CASE WHEN $13 = 'hidden' THEN 'manual' END,
		        CASE WHEN $13 <> 'draft' THEN `+date+`::timestamptz END, CASE WHEN $14 THEN now() END, CASE WHEN $14 THEN $15::uuid END)`,
		v.id, series, number, itemType, category, v.title, slug, v.description, v.seconds, source, youtube, audio, state, deleted, seededAdminID,
	); err != nil {
		return fmt.Errorf("lesson %q: %w", v.title, err)
	}
	return nil
}

func (s *publicSeeder) series(id, title, slug, description, category, status, award, state string, matn any) error {
	deleted := state == "deleted"
	if deleted {
		state = "published"
	}
	if err := s.exec(`
		INSERT INTO series (id, title, slug, description, category_id, status, award_type, matn_asset_id, state, hidden_reason,
		                    published_at, deleted_at, deleted_by)
		VALUES ($1::uuid, $2, $3, $4, (SELECT id FROM categories WHERE name = $5), $6, $7, $8::uuid, $9,
		        CASE WHEN $9 = 'hidden' THEN 'manual' END, CASE WHEN $9 <> 'draft' THEN '2025-01-01T12:00:00Z'::timestamptz END,
		        CASE WHEN $10 THEN now() END, CASE WHEN $10 THEN $11::uuid END)`,
		id, title, slug, description, category, status, award, matn, state, deleted, seededAdminID); err != nil {
		return fmt.Errorf("series %q: %w", title, err)
	}
	return nil
}

// The public series of the prototype (Series.dc.html), with its numbers of
// lessons and its hours.
const (
	tawhidSeriesID   = "5e000000-0000-0000-0000-000000000001"
	nawawiSeriesID   = "5e000000-0000-0000-0000-000000000002"
	juzAmmaSeriesID  = "5e000000-0000-0000-0000-000000000003"
	abiShujaSeriesID = "5e000000-0000-0000-0000-000000000004"
	riyadSeriesID    = "5e000000-0000-0000-0000-000000000005"
	seededYouTubeID  = "xxxxxxxxxxx"
	// Lesson 3 of the Forty, which the Track artboard's answer points into.
	nawawiSeriesLesson = "1e550000-0000-0000-0002-000000000003"
	secretYouTubeID    = "SECRET-0001"
	secretIDPrefix     = "5ec2e7"
	nawawiMatnSize     = 1_258_291 // 1.2 MB, as drawn
	onePagePDFFixture  = "../frontend/e2e/fixtures/one-page.pdf"
)

func lessonID(series, number int) string {
	return fmt.Sprintf("1e550000-0000-0000-%04d-%012d", series, number)
}

func seedPublicContent(ctx context.Context, tx pgx.Tx) error {
	store, err := testObjectStore(ctx)
	if err != nil {
		return err
	}
	s := &publicSeeder{ctx: ctx, tx: tx, store: store}
	for _, step := range []struct {
		name string
		run  func() error
	}{
		{"settings", s.settings}, {"taxonomy", s.taxonomy}, {"الأربعين", s.nawawi}, {"the other series", s.otherSeries},
		{"standalone items", s.standalone}, {"secrets", s.secrets}, {"schedule", s.schedule}, {"questions", s.questions},
	} {
		if err := step.run(); err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
	}
	return nil
}

// settings are the prototype's own words (Schedule.dc.html, About.dc.html), and
// links that lead to nobody's channel. The intake is open, as an admin opens it,
// and a bot is there, as the worker writes down once Telegram named it.
func (s *publicSeeder) settings() error {
	if err := s.exec(`INSERT INTO service_checks (name, ok, detail) VALUES ('telegram', true, '{"username": "alshimy_example_bot"}')`); err != nil {
		return err
	}
	return s.exec(`UPDATE site_settings SET question_intake_open = true, mosque_name = 'مسجد الدفراوي', mosque_address = '[عنوان المسجد]',
		mosque_map_url = 'https://maps.example.com/mosque', sheikh_role_line = 'مدرّس بمسجد الدفراوي',
		about_text = '[نشأة الشيخ وطلبه للعلم وشيوخه ومؤلفاته، بالنص اللي يكتبه الشيخ]',
		youtube_url = 'https://youtube.example.com/channel', facebook_url = 'https://facebook.example.com/page',
		telegram_url = 'https://telegram.example.com/channel', telegram_bot_url = 'https://telegram.example.com/bot' WHERE id = 1`)
}

func (s *publicSeeder) taxonomy() error {
	for order, name := range []string{"عقيدة", "فقه", "تفسير", "حديث", "سيرة", "رقائق", "SECRET-علم"} {
		if err := s.exec(`INSERT INTO categories (name, slug, sort_order) VALUES ($1, $1, $2)`, name, order+1); err != nil {
			return err
		}
	}
	return s.exec(`INSERT INTO item_types (name, slug, sort_order) VALUES ('SECRET-نوع', 'SECRET-type', 9)`)
}

// nawawi is the series of SeriesDetail.dc.html and Lesson.dc.html: 42 lessons
// and 31 hours, whose first eight have the drawn titles, dates and lengths.
func (s *publicSeeder) nawawi() error {
	onePage, err := os.ReadFile(onePagePDFFixture)
	if err != nil {
		return err
	}
	matn := append(onePage, bytes.Repeat([]byte("\n"), nawawiMatnSize-len(onePage))...)
	matnID, err := s.file("f11e00", "DOCUMENT", "متن الأربعين النووية.pdf", matn, nil)
	if err != nil {
		return err
	}
	if err := s.series(nawawiSeriesID, "شرح الأربعين النووية", "شرح-الأربعين-النووية",
		"شرح الأحاديث الأربعين التي جمعها الإمام النووي، حديثًا حديثًا، في مسجد الدفراوي.",
		"حديث", "completed", "ijazah", "published", matnID); err != nil {
		return err
	}
	for i, drawn := range []struct {
		title, description string
		seconds            int
		audioOnly          bool
	}{
		{"الحديث الأول: إنما الأعمال بالنيات", "", 38 * 60, false},
		{"الحديث الثاني: حديث جبريل", "", 45 * 60, false},
		{"الحديث الثالث: بني الإسلام على خمس", "شرح حديث ابن عمر رضي الله عنهما في أركان الإسلام الخمسة، ومعنى البناء، والفرق بين الإسلام والإيمان.", 42*60 + 15, false},
		{"الحديث الرابع: إن أحدكم يجمع خلقه", "", 59 * 60, false},
		{"الحديث الخامس: من أحدث في أمرنا هذا", "", 41 * 60, true},
		{"الحديث السادس: الحلال بيّن والحرام بيّن", "", 48 * 60, false},
		{"الحديث السابع: الدين النصيحة", "", 55 * 60, false},
		{"الحديث الثامن: أمرت أن أقاتل الناس", "", 62 * 60, true},
	} {
		number := i + 1
		audio, err := s.audio(fmt.Sprintf("الأربعين النووية %02d.mp3", number), drawn.seconds)
		if err != nil {
			return err
		}
		youtube := seededYouTubeID
		if drawn.audioOnly {
			youtube = ""
		}
		if err := s.lesson(seedLesson{
			id: lessonID(2, number), series: nawawiSeriesID, number: number, title: drawn.title, description: drawn.description,
			recordedAt: fmt.Sprintf("2025-03-%02d", 2+number), seconds: drawn.seconds, youtube: youtube, audio: audio, state: "published",
		}); err != nil {
			return err
		}
	}
	// The matn is also a file of the third lesson, as drawn. A file belongs to
	// one attachment, so it is a second copy.
	lessonMatn, err := s.file("f11e00", "DOCUMENT", "متن الأربعين النووية.pdf", matn, nil)
	if err != nil {
		return err
	}
	if err := s.exec(`INSERT INTO item_attachments (item_id, asset_id, title) VALUES ($1::uuid, $2::uuid, 'متن الأربعين النووية')`,
		lessonID(2, 3), lessonMatn); err != nil {
		return err
	}
	const rest = 2594 // the length that brings the 42 lessons to 31 hours
	audio, err := s.audio("الأربعين النووية.mp3", rest)
	if err != nil {
		return err
	}
	last := time.Date(2025, time.December, 2, 0, 0, 0, 0, time.UTC)
	for number := 9; number <= 42; number++ {
		if err := s.lesson(seedLesson{
			id: lessonID(2, number), series: nawawiSeriesID, number: number, title: fmt.Sprintf("الحديث %d", number),
			recordedAt: last.AddDate(0, 0, -7*(42-number)).Format(time.DateOnly), seconds: rest, youtube: seededYouTubeID, audio: audio, state: "published",
		}); err != nil {
			return err
		}
	}
	return nil
}

// otherSeries are the four other series of the prototype. The lessons of one
// series share one file, so their length is the same and it is real.
func (s *publicSeeder) otherSeries() error {
	for _, v := range []struct {
		id, title, slug, category, status, award, lastDate string
		index, lessons, seconds                            int
		titles                                             map[int]string
	}{
		{tawhidSeriesID, "شرح كتاب التوحيد", "شرح-كتاب-التوحيد", "عقيدة", "ongoing", "none", "(" + today + " - 2)", 1, 24, 55 * 60,
			map[int]string{24: "باب فضل التوحيد"}},
		{juzAmmaSeriesID, "تفسير جزء عمّ", "تفسير-جزء-عم", "تفسير", "ongoing", "none", "(" + today + " - 6)", 3, 18, 2800, nil},
		{abiShujaSeriesID, "شرح متن أبي شجاع", "شرح-متن-أبي-شجاع", "فقه", "completed", "certificate", "2025-10-30", 4, 36, 2900,
			map[int]string{1: "مقدمة الكتاب", 2: "كتاب الطهارة: أقسام المياه", 3: "باب الآنية", 4: "باب السواك", 5: "باب الوضوء", 6: "باب المسح على الخفين",
				10: "كتاب الصلاة (1)", 11: "باب صفة الصلاة", 12: "كتاب الصلاة (2)", 13: "كتاب الصلاة (3)", 14: "كتاب الصلاة (4)",
				15: "كتاب الصلاة (5)", 16: "كتاب الصلاة (6)", 17: "كتاب الصلاة (7)", 18: "كتاب الصلاة (8)"}},
		{riyadSeriesID, "شرح رياض الصالحين", "شرح-رياض-الصالحين", "رقائق", "ongoing", "none", "(" + today + " - 5)", 5, 61, 2833, nil},
	} {
		if err := s.series(v.id, v.title, v.slug, "", v.category, v.status, v.award, "published", nil); err != nil {
			return err
		}
		audio, err := s.audio(v.title+".mp3", v.seconds)
		if err != nil {
			return err
		}
		// Only the newest lesson of an ongoing series moves with today's date.
		before := time.Date(2025, time.October, 30, 0, 0, 0, 0, time.UTC)
		for number := 1; number <= v.lessons; number++ {
			title := v.titles[number]
			if title == "" {
				title = fmt.Sprintf("المجلس %d", number)
			}
			date := before.AddDate(0, 0, -7*(v.lessons-number)).Format(time.DateOnly)
			if number == v.lessons {
				date = v.lastDate
			}
			if err := s.lesson(seedLesson{
				id: lessonID(v.index, number), series: v.id, number: number, title: title, recordedAt: date,
				seconds: v.seconds, youtube: seededYouTubeID, audio: audio, state: "published",
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// standalone are the five items of Series.dc.html, second tab.
func (s *publicSeeder) standalone() error {
	for i, v := range []struct {
		title, slug, itemType, category, date string
		minutes                               int
		audioOnly                             bool
	}{
		{"قسوة القلب وعلاجها", "قسوة-القلب-وعلاجها", "موعظة", "رقائق", "2025-12-12", 25, false},
		{"خطبة: فضل العشر الأوائل", "خطبة-فضل-العشر-الأوائل", "خطبة", "سيرة", "2025-12-05", 32, true},
		{"كيف تطلب العلم؟", "كيف-تطلب-العلم", "محاضرة", "رقائق", "2025-11-28", 54, false},
		{"الصبر عند المصيبة", "الصبر-عند-المصيبة", "موعظة", "رقائق", "2025-11-20", 18, true},
		{"خطبة: حقوق الجار", "خطبة-حقوق-الجار", "خطبة", "حديث", "2025-11-14", 29, false},
	} {
		audio, err := s.audio(v.title+".mp3", v.minutes*60)
		if err != nil {
			return err
		}
		youtube := seededYouTubeID
		if v.audioOnly {
			youtube = ""
		}
		if err := s.lesson(seedLesson{
			id: fmt.Sprintf("17e00000-0000-0000-0000-%012d", i+1), itemType: v.itemType, category: v.category, title: v.title, slug: v.slug,
			recordedAt: v.date, seconds: v.minutes * 60, youtube: youtube, audio: audio, state: "published",
		}); err != nil {
			return err
		}
	}
	return nil
}

// secrets are what no visitor may ever see: a draft, a hidden and a deleted
// series, lesson and standalone item. Each secret series holds a lesson that is
// published in its own row, and the secret lessons of a public series are newer
// than its last public one, so a query that forgets a rule shows at once.
func (s *publicSeeder) secrets() error {
	next := 0
	id := func() string { next++; return fmt.Sprintf("%s1d-0000-0000-0000-%012d", secretIDPrefix, next) }
	file := func() (string, error) {
		seconds := 60
		return s.file(secretIDPrefix, "AUDIO", "SECRET-file.mp3", silentMP3(seconds), &seconds)
	}
	lesson := func(v seedLesson) error {
		audio, err := file()
		if err != nil {
			return err
		}
		v.id, v.audio, v.youtube, v.seconds = id(), audio, secretYouTubeID, 60
		v.title, v.description, v.recordedAt = "SECRET-الصلاة "+v.title, "SECRET-الصلاة وصف", "("+today+" - 1)"
		if err := s.lesson(v); err != nil {
			return err
		}
		attachment, err := s.file(secretIDPrefix, "DOCUMENT", "SECRET-file.pdf", []byte("%PDF-1.4\n%%EOF\n"), nil)
		if err != nil {
			return err
		}
		return s.exec(`INSERT INTO item_attachments (item_id, asset_id, title) VALUES ($1::uuid, $2::uuid, 'SECRET-مرفق')`, v.id, attachment)
	}
	for i, state := range []string{"draft", "hidden", "deleted"} {
		category := []string{"SECRET-علم", "فقه", "عقيدة"}[i]
		seriesID := id()
		if err := s.series(seriesID, "SECRET-الصلاة سلسلة "+state, "SECRET-series-"+state, "SECRET-الصلاة وصف", category, "ongoing", "none", state, nil); err != nil {
			return err
		}
		if err := lesson(seedLesson{series: seriesID, number: 1, title: "درس سلسلة " + state, state: "published"}); err != nil {
			return err
		}
		if err := lesson(seedLesson{series: tawhidSeriesID, number: 25 + i, title: "درس " + state, state: state}); err != nil {
			return err
		}
		itemType := []string{"SECRET-نوع", "موعظة", "خطبة"}[i]
		if err := lesson(seedLesson{itemType: itemType, category: category, slug: "SECRET-item-" + state, title: "محاضرة " + state, state: state}); err != nil {
			return err
		}
	}
	return nil
}

// schedule is the week of Schedule.dc.html, and one entry that is switched off
// and points to the hidden series. The last day of a notice is written out in the
// admin panel, so it is a fixed one: the pictures stay the same from day to day.
func (s *publicSeeder) schedule() error {
	for order, v := range []struct {
		weekday                 int
		time, title, note, slug string
		notice                  any
		active                  bool
	}{
		{1, "بعد الفجر", "تفسير جزء عمّ", "كل أسبوع", "تفسير-جزء-عم", nil, true},
		{2, "بعد المغرب", "شرح كتاب التوحيد", "كل أسبوع", "شرح-كتاب-التوحيد", nil, true},
		{4, "بعد العشاء", "شرح رياض الصالحين", "كل أسبوع · بث مباشر", "شرح-رياض-الصالحين", nil, true},
		{6, "بعد المغرب", "شرح متن أبي شجاع", "كل أسبوع", "شرح-متن-أبي-شجاع", "درس الخميس ملغي هذا الأسبوع، ويرجع الخميس الجاي إن شاء الله.", true},
		{7, "الخطبة", "خطبة الجمعة", "بتترفع في المحاضرات المتفرقة", "", nil, true},
		{3, "SECRET-وقت", "SECRET-موعد", "SECRET-ملاحظة", "SECRET-series-hidden", "SECRET-تنبيه", false},
	} {
		if err := s.exec(`
			INSERT INTO schedule_entries (weekday, time_text, title, note, series_id, sort_order, active, notice, notice_until, cancelled)
			VALUES ($1, $2, $3, $4, (SELECT id FROM series WHERE slug = NULLIF($5, '')), $6, $7, $8,
			        CASE WHEN $8::text IS NOT NULL THEN DATE '2099-12-31' END, $8::text IS NOT NULL)`,
			v.weekday, v.time, v.title, v.note, v.slug, order+1, v.active, v.notice); err != nil {
			return fmt.Errorf("%s: %w", v.title, err)
		}
	}
	return nil
}

// voice is a recorded answer that belongs to no question yet.
func (s *publicSeeder) voice() error {
	if err := s.store.PutObject(s.ctx, seededVoiceFolder+"answer.mp3", silentMP3(seededVoiceLength), "audio/mpeg"); err != nil {
		return err
	}
	if err := s.exec(`INSERT INTO media_assets (id, kind, owner_account_id) VALUES ($1::uuid, 'VOICE', $2::uuid)`, seededVoiceID, seededAdminID); err != nil {
		return err
	}
	return s.exec(`
		INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version,
		                                  content_type, size_bytes, duration_sec, voice_folder)
		VALUES ($1::uuid, $1::uuid, 'VOICE', 'READY', 'source/' || $1::text, 'v1', 'audio/webm', 1000, $2, $3)`,
		seededVoiceID, seededVoiceLength, seededVoiceFolder)
}

// publishedVoice is the public copy of the recording, as publishing makes it.
func (s *publicSeeder) publishedVoice(name string) (string, error) {
	key := "answers/" + name + "/answer.mp3"
	if err := s.store.CopyAnswerToPublic(s.ctx, seededVoiceFolder+"answer.mp3", key); err != nil {
		return "", err
	}
	return key, s.exec(`INSERT INTO public_voice_copies (key) VALUES ($1)`, key)
}

// questions are published answers, whose askers are gone already, and two that
// nobody but an admin may see: one that waits, and one with a private answer. The
// newest has all that an answer can have, the second a recording alone, and the
// oldest a longer text beside its title.
func (s *publicSeeder) questions() error {
	if err := s.voice(); err != nil {
		return fmt.Errorf("recording: %w", err)
	}
	for i, v := range []struct {
		title, more, body, category, visibility string
		voice, lesson                           bool
	}{
		{title: "سؤال تجريبي عن الجمع بين الصلاتين في السفر", more: "سؤال تجريبي أطول، بكل اللي السائل كتبه عن السفر.",
			body: "[نص رد الشيخ]", category: "فقه", visibility: "publishable"},
		{title: "سؤال تجريبي عن قصر الصلاة في السفر القصير", category: "فقه", visibility: "publishable", voice: true},
		{title: "سؤال تجريبي عن فضل سورة الكهف", body: "[نص رد الشيخ]", category: "تفسير", visibility: "publishable", voice: true, lesson: true},
		{body: "SECRET-الصلاة رد خاص", category: "فقه", visibility: "private"},
		{category: "SECRET-علم"},
	} {
		asked := "SECRET-الصلاة سؤال تجريبي كما كتبه صاحبه"
		sent := time.Now().AddDate(0, 0, i-10)
		if v.title != "" {
			// A day that its page writes, and a picture shows, is the same one every day.
			sent = time.Date(2025, time.December, 11+i, 10, 0, 0, 0, time.UTC)
		}
		if err := s.exec(`
			INSERT INTO questions (id, request_id, code, track_hash, email, body, category_id, channel, created_at)
			VALUES ($1::uuid, $1::uuid, $2, sha256($2::text::bytea), 'SECRET-asker@example.com', $3, (SELECT id FROM categories WHERE slug = $4), 'email',
			        $5)`,
			fmt.Sprintf("%s0a-0000-0000-0000-%012d", secretIDPrefix, 900+i), fmt.Sprintf("Q-SEED%d", 2+i), asked, v.category, sent.AddDate(0, 0, -10)); err != nil {
			return fmt.Errorf("question %d: %w", i, err)
		}
		if v.visibility == "" {
			continue
		}
		var voice, lesson *string
		if v.voice {
			voice = new(seededVoiceID)
		}
		if v.lesson {
			lesson = new(nawawiSeriesLesson)
		}
		id := fmt.Sprintf("%s0a-0000-0000-0000-%012d", secretIDPrefix, 900+i)
		if err := s.exec(`INSERT INTO answers (question_id, body, visibility, drafted_by, sent_by, sent_at, voice_version_id, item_id, item_at_sec)
			VALUES ($1::uuid, $2, $3, $4::uuid, $4::uuid, $5, $6::uuid, $7::uuid, CASE WHEN $7::uuid IS NOT NULL THEN 760 END)`,
			id, v.body, v.visibility, seededAdminID, sent, voice, lesson); err != nil {
			return fmt.Errorf("answer %d: %w", i, err)
		}
		if err := s.exec(`UPDATE questions SET status = 'answered', finished_at = $2 WHERE id = $1::uuid`, id, sent); err != nil {
			return fmt.Errorf("answered %d: %w", i, err)
		}
		if v.title == "" {
			continue
		}
		var key *string
		if v.voice {
			made, err := s.publishedVoice(fmt.Sprintf("%032x", i))
			if err != nil {
				return fmt.Errorf("public recording %d: %w", i, err)
			}
			key = &made
		}
		if err := s.exec(`UPDATE questions SET email = NULL, personal_deleted_at = now(), public_title = $2, public_body = $5, public_voice_key = $6,
				public_number = nextval('question_public_numbers'), published_at = $4, published_by = $3::uuid
			WHERE id = $1::uuid`, id, v.title, seededAdminID, sent.AddDate(0, 0, 1), v.more, key); err != nil {
			return fmt.Errorf("published %d: %w", i, err)
		}
	}
	return nil
}
