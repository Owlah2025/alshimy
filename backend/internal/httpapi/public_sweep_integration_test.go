//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// sweepStates are the four states a record can be in. Only published is public.
var sweepStates = []string{"published", "draft", "hidden", "deleted"}

// sweepSeriesKinds are series in the four states with a published exam each, and
// public ones whose exam a visitor may not see, or not begin yet.
var sweepSeriesKinds = []struct {
	name, state, status string
	// exam is how the exam stands, and shows what a visitor may know of it.
	exam, shows string
}{
	{"published", "published", "completed", "published", "open"},
	{"draft", "draft", "completed", "published", ""},
	{"hidden", "hidden", "completed", "published", ""},
	{"deleted", "deleted", "completed", "published", ""},
	{"goes-on", "published", "ongoing", "published", "waits"},
	{"exam-in-work", "published", "completed", "draft", ""},
	{"exam-closed", "published", "completed", "closed", ""},
}

// sweepStore writes records whose every text, address name and upload name has
// a marker, PUBLIC- or SECRET-, and remembers the ids of the secret ones.
type sweepStore struct {
	*testing.T
	pool    *pgxpool.Pool
	account string
	student string
	secrets []string
}

func (s *sweepStore) exec(sql string, args ...any) {
	s.Helper()
	if _, err := s.pool.Exec(context.Background(), sql, args...); err != nil {
		s.Fatalf("storing a record: %v\n%s", err, sql)
	}
}

func (s *sweepStore) id(public bool) string {
	id := uuid.NewString()
	if !public {
		s.secrets = append(s.secrets, id)
	}
	return id
}

func marked(public bool, text string) string {
	if public {
		return "PUBLIC-" + text
	}
	return "SECRET-" + text
}

func (s *sweepStore) file(kind, contentType, suffix, name string, public bool) string {
	s.Helper()
	asset, version := s.id(public), s.id(public)
	s.exec(`INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ($1::uuid, $2::media_asset_kind, $3::uuid, 'PUBLIC')`,
		asset, kind, s.account)
	s.exec(`INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version,
			content_type, size_bytes, duration_sec, public_key, original_filename)
		VALUES ($1::uuid, $2::uuid, $3::media_asset_kind, 'READY', $4, $5, $6, 1000, 60, $7, $8)`,
		version, asset, kind, marked(public, "source/"+version), marked(public, version), contentType,
		"media/"+asset+"/"+version+"."+suffix, marked(public, name)+"."+suffix)
	return version
}

// film is our own video with its sound. Its files lie under its own id, and the
// name of its original is marked.
func (s *sweepStore) film(public bool) string {
	s.Helper()
	asset, version := s.id(public), s.id(public)
	s.exec(`INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ($1::uuid, 'VIDEO', $2::uuid, 'PUBLIC')`, asset, s.account)
	s.exec(`INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version,
			content_type, size_bytes, trusted_duration_ms, public_key, sound_key, sound_size_bytes, original_filename)
		VALUES ($1::uuid, $2::uuid, 'VIDEO', 'READY', $3, $3, 'video/mp4', 1000, 60000, $4 || 'master.m3u8', $4 || 'sound.mp3', 480, $3)`,
		version, asset, marked(false, "original "+version), "media/"+version+"/hls/0123456789abcdef01234567/")
	s.exec(`INSERT INTO video_renditions (asset_version_id, name, storage_object_key) VALUES ($1::uuid, '720p', $2)`,
		version, "media/"+version+"/hls/0123456789abcdef01234567/720p/playlist.m3u8")
	return version
}

// exam is an exam whose every text is secret, with changes that are not published
// and an attempt of a student. Its state is published, closed or draft.
func (s *sweepStore) exam(series, state string) {
	s.Helper()
	exam, version, right := s.id(false), s.id(false), s.id(false)
	document := fmt.Sprintf(`{"questions":[{"id":%q,"kind":"choice","text":"SECRET-سؤال تجريبي 1","options":[{"id":%q,"text":"SECRET-اختيار 1"},{"id":%q,"text":"SECRET-اختيار 2"}],
		"right":%q,"explanation":"SECRET-توضيح"},{"id":%q,"kind":"essay","text":"SECRET-سؤال تجريبي 2","points":5,"max_length":1500,"notes":"SECRET-نقاط"}]}`,
		s.id(false), right, s.id(false), right, s.id(false))
	s.exec(`INSERT INTO exams (id, series_id, draft, created_by, updated_by) VALUES ($1::uuid, $2::uuid, $3::jsonb, $4::uuid, $4::uuid)`, exam, series, document, s.account)
	if state == "draft" {
		return
	}
	s.exec(`INSERT INTO exam_versions (id, exam_id, number, series_title, content, questions, essays, points, essay_points, created_by)
		VALUES ($1::uuid, $2::uuid, 1, 'SECRET-سلسلة', $3::jsonb, 2, 1, 6, 5, $4::uuid)`, version, exam, document, s.account)
	s.exec(`UPDATE exams SET published_version_id = $2::uuid, duration_min = 20, max_attempts = 3 WHERE id = $1::uuid`, exam, version)
	if state == "published" {
		s.exec(`UPDATE exams SET published_at = now(), published_by = $2::uuid WHERE id = $1::uuid`, exam, s.account)
	}
	attempt := s.id(false)
	s.exec(`INSERT INTO exam_attempts (id, exam_id, version_id, account_id, status, started_at, deadline_at, pass_pct, question_order, submitted_at, submitted_by, auto_points)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'pending_grading', now() - interval '1 hour', now(), 60, '[]', now(), 'student', 1)`, attempt, exam, version, s.student)
	s.exec(`INSERT INTO attempt_answers (attempt_id, question_id, essay) VALUES ($1::uuid, $2::uuid, 'SECRET-إجابة')`, attempt, s.id(false))
}

// state turns one of the four states into the columns that hold it.
func (s *sweepStore) state(table, id, state string) {
	s.Helper()
	switch state {
	case "published":
		s.exec(`UPDATE `+table+` SET state = 'published', published_at = now() WHERE id = $1::uuid`, id)
	case "hidden":
		s.exec(`UPDATE `+table+` SET state = 'hidden', hidden_reason = 'manual', published_at = now() WHERE id = $1::uuid`, id)
	case "deleted":
		s.exec(`UPDATE `+table+` SET state = 'published', published_at = now(), deleted_at = now(), deleted_by = $2::uuid WHERE id = $1::uuid`, id, s.account)
	}
}

// promo is an announcement that shows from so many days after today to so many.
func (s *sweepStore) promo(public bool, from, to int) {
	s.Helper()
	s.exec(`INSERT INTO promos (id, title, subtitle, image_asset_id, link, button_label, starts_on, ends_on, created_by, updated_by)
		SELECT $1::uuid, $2, $3, $4::uuid, $5, $6, today + $7::int, today + $8::int, $9::uuid, $9::uuid
		  FROM (SELECT (now() AT TIME ZONE 'Africa/Cairo')::date AS today) t`,
		s.id(false), marked(public, "إعلان"), marked(public, "سطر"), s.file("IMAGE", "image/png", "png", "promo", public),
		"/"+marked(public, "link"), marked(public, "زرار"), from, to, s.account)
}

// youtubeID is a valid id of eleven characters with the marker in it.
func youtubeID(public bool, number int) string {
	return fmt.Sprintf("%s%04d", marked(public, ""), number)
}

func (s *sweepStore) records() sweepRecords {
	s.Helper()
	var records sweepRecords
	category := uuid.NewString()
	s.exec(`INSERT INTO categories (id, name, slug, sort_order) VALUES ($1::uuid, 'PUBLIC-علم', 'PUBLIC-علم', 100)`, category)
	secretCategory := s.id(false)
	s.exec(`INSERT INTO categories (id, name, slug, sort_order) VALUES ($1::uuid, 'SECRET-علم', 'SECRET-علم', 101)`, secretCategory)

	video := 0
	for _, kind := range sweepSeriesKinds {
		seriesState := kind.name
		public := kind.state == "published"
		id := s.id(public)
		series := sweepSeries{slug: marked(public, "سلسلة-"+seriesState), marker: marked(public, "سلسلة "+seriesState), public: public, exam: kind.shows}
		cover := s.file("IMAGE", "image/png", "png", "cover "+seriesState, public)
		matn := s.file("DOCUMENT", "application/pdf", "pdf", "matn "+seriesState, public)
		in := category
		if !public {
			in = secretCategory
		}
		s.exec(`INSERT INTO series (id, title, slug, description, category_id, cover_asset_id, matn_asset_id, created_by, updated_by)
			VALUES ($1::uuid, $2, $3, $4, $5::uuid, $6::uuid, $7::uuid, $8::uuid, $8::uuid)`,
			id, series.marker, series.slug, marked(public, "وصف"), in, cover, matn, s.account)
		s.state("series", id, kind.state)
		s.exec(`UPDATE series SET status = $2, award_type = 'ijazah' WHERE id = $1::uuid`, id, kind.status)
		s.exam(id, kind.exam)
		records.series = append(records.series, series)
		// The time of a lesson at the mosque is public, and what it says of a secret
		// series is nothing.
		s.exec(`INSERT INTO schedule_entries (weekday, time_text, title, series_id, created_by, updated_by)
			VALUES (1, 'PUBLIC-وقت', $1, $2::uuid, $3::uuid, $3::uuid)`, "PUBLIC-موعد "+seriesState, id, s.account)

		// The public lesson has a secret one before it and two after it.
		for index, lessonState := range []string{"draft", "published", "hidden", "deleted"} {
			video++
			public := public && lessonState == "published"
			lesson := sweepLesson{series: series, number: index + 1, public: public, marker: marked(public, "درس "+seriesState+" "+lessonState)}
			lessonID := s.id(public)
			lesson.id = lessonID
			audio := s.file("AUDIO", "audio/mpeg", "mp3", lesson.marker, public)
			s.exec(`INSERT INTO items (id, series_id, number, title, description, recorded_at, duration_sec, video_source, youtube_video_id,
					audio_asset_id, created_by, updated_by)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5, '2026-12-01', 60, 'youtube', $6, $7::uuid, $8::uuid, $8::uuid)`,
				lessonID, id, lesson.number, lesson.marker, marked(public, "شرح"), youtubeID(public, video), audio, s.account)
			s.exec(`INSERT INTO item_attachments (id, item_id, asset_id, title) VALUES ($1::uuid, $2::uuid, $3::uuid, $4)`,
				s.id(public), lessonID, s.file("DOCUMENT", "application/pdf", "pdf", lesson.marker, public), marked(public, "مرفق"))
			// A film on its way is as secret beside a public lesson as beside a draft.
			s.exec(`UPDATE items SET pending_video_asset_id = $2::uuid WHERE id = $1::uuid`, lessonID, s.film(false))
			s.state("items", lessonID, lessonState)
			records.lessons = append(records.lessons, lesson)
		}
	}

	for _, entry := range []struct {
		title, notice, until string
		active               bool
	}{
		{"PUBLIC-موعد بتنبيه", "PUBLIC-تنبيه", "2999-12-31", true},
		{"PUBLIC-موعد بتنبيه انتهى", "SECRET-تنبيه", "2020-01-01", true},
		{"SECRET-موعد متوقف", "SECRET-تنبيه", "2999-12-31", false},
	} {
		s.exec(`INSERT INTO schedule_entries (id, weekday, time_text, title, notice, notice_until, cancelled, active)
			VALUES ($1::uuid, 2, 'PUBLIC-وقت', $2, $3, $4::date, true, $5)`, s.id(false), entry.title, entry.notice, entry.until, entry.active)
	}

	// One manual stream is on. One is over, and what the channel showed is ten
	// minutes old. Who started a stream is secret, and so is its id.
	s.exec(`INSERT INTO live_overrides (id, platform, url, show_as, title, started_by, ends_at)
		VALUES ($1::uuid, 'telegram', 'https://t.me/PUBLIC-1', 'card', 'PUBLIC-بث', $2::uuid, now() + interval '1 hour')`, s.id(false), s.account)
	s.exec(`INSERT INTO live_overrides (id, platform, url, show_as, title, started_by, started_at, ends_at, stopped_at)
		VALUES ($1::uuid, 'telegram', 'https://t.me/SECRET-1', 'card', 'SECRET-بث', $2::uuid, now() - interval '1 day', now(), now())`, s.id(false), s.account)
	s.exec(`UPDATE site_settings SET youtube_url = 'https://www.youtube.com/@PUBLIC-1'`)
	s.exec(`UPDATE youtube_live SET channel_link = 'https://www.youtube.com/@PUBLIC-1', channel_id = 'SECRET-id', channel_title = 'SECRET-قناة',
			uploads_playlist_id = 'SECRET-list', video_id = $1, title = 'SECRET-بث', started_at = now(), checked_at = now() - interval '10 minutes'`,
		youtubeID(false, 9000))

	// Announcements of another day. Today's has a test of its own at the end: while
	// it shows, the front page does not show the series.
	s.promo(false, -9, -1)
	s.promo(false, 1, 9)

	types := map[bool]string{}
	for _, public := range []bool{true, false} {
		types[public] = s.id(public)
		s.exec(`INSERT INTO item_types (id, name, slug) VALUES ($1::uuid, $2, $2)`, types[public], marked(public, "نوع"))
	}
	for _, state := range sweepStates {
		video++
		public := state == "published"
		single := sweepSingle{id: s.id(public), slug: marked(public, "مفردة-"+state), marker: marked(public, "مفردة "+state), public: public}
		in := category
		if !public {
			in = secretCategory
		}
		// Our own film and its sound, in place of a link from before.
		s.exec(`INSERT INTO items (id, item_type_id, category_id, slug, title, description, recorded_at, video_source, video_asset_id,
				previous_youtube_video_id, created_by, updated_by)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, '2026-12-01', 'r2', $7::uuid, $8, $9::uuid, $9::uuid)`,
			single.id, types[public], in, single.slug, single.marker, marked(public, "شرح"), s.film(public), youtubeID(false, video), s.account)
		s.exec(`INSERT INTO item_attachments (id, item_id, asset_id, title) VALUES ($1::uuid, $2::uuid, $3::uuid, $4)`,
			s.id(public), single.id, s.file("DOCUMENT", "application/pdf", "pdf", single.marker, public), marked(public, "مرفق"))
		s.state("items", single.id, state)
		records.singles = append(records.singles, single)
	}
	records.questions = s.questions(records, category, secretCategory)
	return records
}

// recording is a recorded answer in the private storage. Its place there is secret,
// also when a copy of it is public.
func (s *sweepStore) recording() string {
	s.Helper()
	asset, version := s.id(false), s.id(false)
	s.exec(`INSERT INTO media_assets (id, kind, owner_account_id, visibility) VALUES ($1::uuid, 'VOICE', $2::uuid, 'PRIVATE')`, asset, s.account)
	s.exec(`INSERT INTO media_asset_versions (id, logical_asset_id, kind, state, storage_object_key, storage_object_version, content_type, size_bytes,
			duration_sec, voice_folder, original_filename)
		VALUES ($1::uuid, $2::uuid, 'VOICE', 'READY', $3, $3, 'audio/webm', 1000, 60, $4, $3)`,
		version, asset, "SECRET-"+version, "voice/"+version+"/0123456789abcdef01234567/")
	return version
}

// questions stores one question in every state. Only a published one with an
// answer that a visitor can see is public, and of that one everything that its
// asker wrote is as secret as the others.
func (s *sweepStore) questions(records sweepRecords, category, secretCategory string) []sweepQuestion {
	s.Helper()
	var stored []sweepQuestion
	var openLesson, hiddenLesson string
	for _, lesson := range records.lessons {
		if lesson.public {
			openLesson = lesson.id
		} else {
			hiddenLesson = lesson.id
		}
	}
	for index, one := range []struct {
		name, status, visibility string
		public, titled, live     bool
		sent, spoken             bool
		text, lesson             string
	}{
		{"بكل شيء", "answered", "publishable", true, true, true, true, true, "PUBLIC-[نص رد الشيخ]", openLesson},
		{"بدرس مخفي", "answered", "publishable", true, true, true, true, false, "PUBLIC-[نص رد الشيخ]", hiddenLesson},
		{"بدرس مخفي وبس", "answered", "publishable", false, true, true, true, false, "", hiddenLesson},
		{"اتشال", "answered", "publishable", false, true, false, true, true, "SECRET-[نص رد الشيخ]", openLesson},
		{"مستني النشر", "answered", "publishable", false, false, false, true, true, "SECRET-[نص رد الشيخ]", openLesson},
		{"خاص", "answered", "private", false, false, false, true, true, "SECRET-[نص رد الشيخ]", openLesson},
		{"مسودة", "in_progress", "publishable", false, false, false, false, true, "SECRET-[نص رد الشيخ]", openLesson},
		{"جديد", "received", "", false, false, false, false, false, "", ""},
		{"مقفول", "closed", "", false, false, false, false, false, "", ""},
	} {
		question := sweepQuestion{number: index + 1, marker: marked(one.public, "سؤال "+one.name), public: one.public}
		in := category
		if !one.public {
			in = secretCategory
		}
		id, voice, key := s.id(false), (*string)(nil), (*string)(nil)
		if one.spoken {
			voice = new(s.recording())
		}
		if one.live && one.spoken {
			key = new(fmt.Sprintf("answers/%032d/answer.mp3", index))
			s.exec(`INSERT INTO public_voice_copies (key) VALUES ($1)`, *key)
		}
		s.exec(`INSERT INTO questions (id, request_id, code, track_hash, start_hash, email, name, body, category_id, channel, telegram_chat_id, telegram_linked_at,
				status, close_reason, finished_at, public_title, public_body, public_number, published_at, published_by, public_voice_key)
			VALUES ($1::uuid, $2::uuid, 'Q-SECR' || substr('ABCDEFGHJ', $3::int, 1), sha256($1::text::bytea), sha256($2::text::bytea), 'SECRET-asker@example.com', 'SECRET-سائل', 'SECRET-كلام السائل بنفسه',
				$4::uuid, 'telegram', 7700000000 + $3::int, now(), $5, CASE WHEN $5 = 'closed' THEN 'duplicate' END, CASE WHEN $5 IN ('answered', 'closed') THEN now() END,
				CASE WHEN $6 THEN $7 END, CASE WHEN $6 THEN $8 ELSE '' END, CASE WHEN $6 THEN $3::int END,
				CASE WHEN $9 THEN now() END, CASE WHEN $9 THEN $10::uuid END, $11)`,
			id, s.id(false), index+1, in, one.status, one.titled, question.marker, marked(one.public, "صيغة للناس"), one.live, s.account, key)
		if one.visibility != "" {
			s.exec(`INSERT INTO answers (question_id, body, voice_version_id, item_id, item_at_sec, visibility, drafted_by, sent_by, sent_at)
				VALUES ($1::uuid, $2, $3::uuid, NULLIF($4, '')::uuid, 61, $5, $6::uuid, CASE WHEN $7 THEN $6::uuid END, CASE WHEN $7 THEN now() END)`,
				id, one.text, voice, one.lesson, one.visibility, s.account, one.sent)
		}
		stored = append(stored, question)
	}
	s.secrets = append(s.secrets, "Q-SECR", "7700000")
	return stored
}

// fieldsIn are the names of all fields of an answer with the way to them, each once.
func fieldsIn(t *testing.T, body string, below string) []string {
	t.Helper()
	var answer any
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		t.Fatalf("%v\n%s", err, body)
	}
	if below != "" {
		answer = answer.(map[string]any)[below]
	}
	seen := map[string]bool{}
	var walk func(any, string)
	walk = func(value any, path string) {
		switch value := value.(type) {
		case map[string]any:
			for name, inner := range value {
				seen[path+name] = true
				walk(inner, path+name+".")
			}
		case []any:
			for _, inner := range value {
				walk(inner, path)
			}
		}
	}
	walk(answer, "")
	return slices.Sorted(maps.Keys(seen))
}

// withoutRequestID is a problem answer without the id of its own request, which
// it says twice and which is the only thing that may differ.
func withoutRequestID(t *testing.T, body string) string {
	t.Helper()
	var answer struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal([]byte(body), &answer); err != nil || answer.RequestID == "" {
		t.Fatalf("not a problem with a request id: %v\n%s", err, body)
	}
	return strings.ReplaceAll(body, answer.RequestID, "")
}

// FR-001, FR-002, FR-003, FR-006, SC-002: every readable address, asked through
// the production router about records in every state, shows the public ones, says
// nothing of the others, and answers their addresses like an unknown one.
func TestPublicSweepShowsNoSecretRecord(t *testing.T) {
	pool := freshHTTPAdmissionPool(t)
	insertHTTPSessionAccount(t, pool, "author@example.com", identity.StatusActive, true)
	store := &sweepStore{T: t, pool: pool}
	if err := pool.QueryRow(context.Background(), `SELECT id::text FROM accounts`).Scan(&store.account); err != nil {
		t.Fatal(err)
	}
	// Who wrote a record is as secret as the hidden records.
	store.secrets = append(store.secrets, store.account)
	store.student = store.id(false)
	store.exec(`INSERT INTO accounts (id, normalized_email, email, role, status, display_name, email_verified_at)
		VALUES ($1::uuid, 'student@example.com', 'student@example.com', 'STUDENT', 'ACTIVE', 'SECRET-طالب', now())`, store.student)
	records := store.records()
	r, _ := productionRouter(t, pool, fixedPrincipals{}, identity.Session{}, nil)

	get := func(path string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		// Search is limited by the visitor's address, and answers nobody without one.
		req.RemoteAddr = "192.0.2.1:1234"
		rec := do(r, req)
		return rec.Code, rec.Body.String()
	}
	status, unknown := get(seriesPath("لا-يوجد"))
	if status != http.StatusNotFound {
		t.Fatalf("an unknown address answers %d: %s", status, unknown)
	}
	unknown = withoutRequestID(t, unknown)

	privateFields := []string{"state", "hidden_reason", "version", "deleted_at", "deleted_by", "created_by", "updated_by",
		"started_by", "ends_at", "detection", "manual", "checked_at", "problem", "starts_on", "ends_on", "when", "shown", "image_asset_id"}
	fields := map[string]map[string]bool{}
	sweep := func(route string, asked []sweepRequest) {
		t.Run(route, func(t *testing.T) {
			shown := 0
			for _, request := range asked {
				status, body := get(request.path)
				if strings.Contains(body, "SECRET-") {
					t.Errorf("%s shows a secret text: %s", request.path, body)
				}
				for _, id := range store.secrets {
					if strings.Contains(body, id) {
						t.Errorf("%s shows the id or the file of a secret record (%s): %s", request.path, id, body)
					}
				}
				for _, field := range privateFields {
					if strings.Contains(body, `"`+field+`"`) {
						t.Errorf("%s has a field %q: %s", request.path, field, body)
					}
				}
				if request.secret {
					if status != http.StatusNotFound {
						t.Errorf("%s belongs to a secret record and answers %d: %s", request.path, status, body)
					} else if got := withoutRequestID(t, body); got != unknown {
						t.Errorf("%s differs from an unknown address:\n%s\n%s", request.path, got, unknown)
					}
					continue
				}
				shown++
				// The sweep asks for the list around a lesson together with the lesson.
				answers := strings.TrimSuffix(route, " with an announcement")
				if strings.Contains(request.path, "/lessons?around=") {
					answers = "/api/v1/series/:slug/lessons"
				}
				if fields[answers] == nil {
					fields[answers] = map[string]bool{}
				}
				for _, name := range fieldsIn(t, body, "") {
					fields[answers][name] = true
				}
				if status != http.StatusOK || request.says == "" || !strings.Contains(body, request.says) {
					t.Errorf("%s answers %d without %q: %s", request.path, status, request.says, body)
				}
			}
			if shown == 0 {
				t.Error("no request of this case reaches a public record; it proves nothing")
			}
		})
	}
	for route, requests := range publicSweepCases {
		sweep(route, requests(records))
	}

	// The site map holds addresses alone, so a secret lesson of a public series would show neither a
	// marked text nor an id in it. It is compared as a whole.
	t.Run("the site map has the public pages and no other", func(t *testing.T) {
		_, body := get("/api/v1/sitemap")
		var answer struct {
			Data []struct {
				Path string `json:"path"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(body), &answer); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, page := range answer.Data {
			got = append(got, page.Path)
		}
		want := []string{"/category/" + url.PathEscape("PUBLIC-علم")}
		for _, series := range records.series {
			if series.public {
				want = append(want, "/series/"+url.PathEscape(series.slug))
			}
			if series.exam == "open" {
				want = append(want, "/exams/"+url.PathEscape(series.slug))
			}
		}
		for _, lesson := range records.lessons {
			if lesson.public {
				want = append(want, "/series/"+url.PathEscape(lesson.series.slug)+"/"+strconv.Itoa(lesson.number))
			}
		}
		for _, single := range records.singles {
			if single.public {
				want = append(want, "/lectures/"+url.PathEscape(single.slug))
			}
		}
		for _, question := range records.questions {
			if question.public {
				want = append(want, "/qa/"+strconv.Itoa(question.number)+"-"+url.PathEscape(content.Slugify(question.marker)))
			}
		}
		sort.Strings(got)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("site map = %q\nwant %q", got, want)
		}
	})

	// FR-033: what a visitor gets of a question is this list. One field more is a
	// change of the contract, and looked at there first.
	t.Run("a question has the fields of the contract and no other", func(t *testing.T) {
		line := []string{"category", "category.name", "category.slug", "number", "parts", "slug", "title"}
		whole := slices.Concat(line, []string{"body", "answered_at", "answer", "answer.text", "answer.voice", "answer.voice.url", "answer.voice.duration_sec",
			"answer.lesson", "answer.lesson.title", "answer.lesson.series", "answer.lesson.series.title", "answer.lesson.series.slug",
			"answer.lesson.number", "answer.lesson.slug", "answer.lesson.at_sec"})
		in := func(list string, fields []string) []string {
			all := []string{list}
			for _, field := range fields {
				all = append(all, list+"."+field)
			}
			return all
		}
		search := "?q=" + url.QueryEscape("سؤال")
		for _, one := range []struct {
			path, below string
			fields      []string
		}{
			{"/api/v1/public-questions", "", slices.Concat(in("data", whole), in("categories", []string{"name", "slug", "count"}), []string{"total", "page", "page_size"})},
			{"/api/v1/public-questions/search" + search, "", append(in("data", whole), "total")},
			{"/api/v1/public-questions/1", "", slices.Concat(whole, in("related", line))},
			{"/api/v1/search" + search, "questions", append(in("data", line), "total")},
			{"/api/v1/home", "questions", line},
		} {
			status, body := get(one.path)
			slices.Sort(one.fields)
			if got := fieldsIn(t, body, one.below); status != http.StatusOK || !slices.Equal(got, one.fields) {
				t.Errorf("%s = %d with the fields %q\nwant %q", one.path, status, got, one.fields)
			}
		}
		// The recording that is public, and the lesson that is not.
		_, body := get("/api/v1/public-questions/1")
		if !strings.Contains(body, `"voice":{"url":"https://media.example/answers/00000000000000000000000000000000/answer.mp3","duration_sec":60}`) {
			t.Errorf("the published recording is not there: %s", body)
		}
		if _, body = get("/api/v1/public-questions/2"); !strings.Contains(body, `"parts":["text"]`) || !strings.Contains(body, `"lesson":null`) {
			t.Errorf("a lesson that nobody sees is there: %s", body)
		}
	})

	// The public film is there, or the sweep proves nothing about films.
	for _, single := range records.singles {
		if single.public {
			for path, says := range map[string]string{"/api/v1/lectures/" + url.PathEscape(single.slug): `"source":"own","url":"https://media.example/media/`, "/api/v1/items/" + single.id + "/playback": `"sound_is_from_video":true`} {
				if _, body := get(path); !strings.Contains(body, says) || !strings.Contains(body, "/sound.mp3") {
					t.Errorf("%s does not name the film: %s", path, body)
				}
			}
		}
	}

	store.promo(true, 0, 0)
	sweep("/api/v1/home with an announcement", []sweepRequest{
		{path: "/api/v1/home", says: `"hero":{"kind":"promo","title":"PUBLIC-إعلان","subtitle":"PUBLIC-سطر","image_url":"https://media.example/`},
		{path: "/api/v1/home", says: `"link":"/PUBLIC-link","button_label":"PUBLIC-زرار"}`},
	})

	// Name for name against the contracts, so that no new field leaves without a decision. What the
	// records of this sweep do not fill, such as the film of a lesson, may be missing below the first level.
	for route, seen := range fields {
		want := map[string]bool{}
		for _, name := range strings.Fields(publicFields[route]) {
			want[name] = true
			if !seen[name] && (!strings.Contains(name, ".") || strings.Contains(name, "exam.")) {
				t.Errorf("%s does not have the field %s of its contract", route, name)
			}
		}
		for name := range seen {
			if !want[name] {
				t.Errorf("%s has the field %s, which no contract gives to everybody", route, name)
			}
		}
	}
}
