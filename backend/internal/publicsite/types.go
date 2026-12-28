package publicsite

import "time"

// The shapes of specs/003-public-site/contracts/http-api.md. None of them has a
// state, a reason, a version, a deletion or an admin's name, and the views they
// are read from do not have one to give.

// File is one published file.
type File struct {
	URL         string `json:"url"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// Term is a علم or a type of standalone item.
type Term struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// SeriesCard is a series in a list. Its numbers count public lessons only, and
// its hours are null while any of those lessons has no duration.
type SeriesCard struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	Slug             string  `json:"slug"`
	Category         Term    `json:"category"`
	Status           string  `json:"status"`
	AwardType        string  `json:"award_type"`
	LessonCount      int     `json:"lesson_count"`
	TotalDurationSec *int64  `json:"total_duration_sec"`
	LastLessonOn     *string `json:"last_lesson_on"`
}

// SeriesHeader is the top of a series page.
type SeriesHeader struct {
	SeriesCard
	Description   string  `json:"description"`
	Matn          *File   `json:"matn"`
	ShareImageURL *string `json:"share_image_url"`
	FirstNumber   *int    `json:"first_number"`
	Exam          *Exam   `json:"exam"`
}

// LessonRow is a lesson in a list. HasVideo is true only for a source this
// version can play.
type LessonRow struct {
	ID          string `json:"id"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	RecordedAt  string `json:"recorded_at"`
	DurationSec *int   `json:"duration_sec"`
	HasVideo    bool   `json:"has_video"`
	HasAudio    bool   `json:"has_audio"`
}

// LessonNumber is what the listening marks need of every lesson of a series.
type LessonNumber struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
}

// Video is a video the page can play: one of YouTube, or our own film.
type Video struct {
	Source    string `json:"source"`
	YouTubeID string `json:"youtube_id,omitempty"`
	*Film
}

// Film is our own video (spec 005). URL is the list of all its levels, which
// have an address of their own as well. DurationSec is the length of the film,
// also when the lesson has a sound file with another one.
type Film struct {
	URL              string  `json:"url"`
	Levels           []Level `json:"levels"`
	DurationSec      int     `json:"duration_sec"`
	SoundIsFromVideo bool    `json:"sound_is_from_video"`
}

// Level is one size of a film.
type Level struct {
	Lines int    `json:"lines"`
	URL   string `json:"url"`
}

// Attachment is a file offered beside a lesson.
type Attachment struct {
	Title string `json:"title"`
	File
}

// Item is what a lesson and a standalone item have in common.
type Item struct {
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	Description   string       `json:"description"`
	RecordedAt    string       `json:"recorded_at"`
	DurationSec   *int         `json:"duration_sec"`
	Video         *Video       `json:"video"`
	Audio         *File        `json:"audio"`
	Attachments   []Attachment `json:"attachments"`
	ShareImageURL *string      `json:"share_image_url"`
	UpdatedAt     time.Time    `json:"updated_at"`
}

// Lesson is one lesson with the lessons beside it.
type Lesson struct {
	Item
	Number   int        `json:"number"`
	Series   SeriesCard `json:"series"`
	Previous *LessonRow `json:"previous"`
	Next     *LessonRow `json:"next"`
	Exam     *Exam      `json:"exam"`
}

// List is one page of a longer list.
type List[T any] struct {
	Data     []T `json:"data"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}
