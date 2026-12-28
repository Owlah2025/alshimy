package httpapi

import "strings"

// under puts the fields into the field that holds them: "series.title".
func under(name string, fields ...string) string {
	all := []string{name}
	for _, field := range strings.Fields(strings.Join(fields, " ")) {
		all = append(all, name+"."+field)
	}
	return strings.Join(all, " ")
}

func shape(fields ...string) string { return strings.Join(fields, " ") }

// The shapes of the contracts of 002 to 007 (contracts/http-api.md of each).
var (
	termFields       = "name slug"
	fileFields       = "url content_type size_bytes"
	seriesCardFields = shape("id title slug status award_type lesson_count total_duration_sec last_lesson_on", under("category", termFields))
	lessonRowFields  = "id number title recorded_at duration_sec has_video has_audio"
	lectureRowFields = shape("id slug title recorded_at duration_sec has_video has_audio", under("type", termFields), under("category", termFields))
	itemFields       = shape("id title description recorded_at duration_sec share_image_url updated_at",
		under("video", "source youtube_id url duration_sec sound_is_from_video", under("levels", "lines url")),
		under("audio", fileFields), under("attachments", "title", fileFields))
	publicExamFields = shape("open questions essays points duration_min max_attempts pass_pct", under("series", "title slug image award"))
	pageFields       = "total page page_size"
	liveFields       = "id platform show_as youtube_id embed_url url title started_at viewers"
	entryFields      = shape("weekday time_text title note notice cancelled", under("series", "slug", under("category", termFields)))
	latestRowFields  = shape("kind", lessonRowFields, lectureRowFields, under("series", "title slug"))
	mosqueFields     = under("mosque", "name address map_url")
	// A published answer of «سؤال وجواب», and the line that leads to it.
	answerLineFields = shape("number slug title parts", under("category", termFields))
	questionFields   = shape(answerLineFields, "body answered_at", under("answer", "text", under("voice", "url duration_sec"),
		under("lesson", "title number slug at_sec", under("series", "title slug"))))
)

// publicFields is every field that an answer to anybody has, for each route of
// the sweep. A new one is written into a contract first, and then here.
var publicFields = map[string]string{
	"/api/v1/site-settings": "site_name sheikh_name sheikh_short_name mosque_line mosque_name youtube_url facebook_url telegram_url telegram_bot_url contact_email",
	"/api/v1/home": shape(under("hero", "kind title subtitle image_url link button_label", under("series", seriesCardFields, "description first_number")),
		under("live", liveFields), under("ongoing_series", seriesCardFields), under("latest", latestRowFields), under("week", entryFields),
		under("categories", termFields, "series_count item_count"), under("questions", answerLineFields)),
	"/api/v1/live":                 under("live", liveFields),
	"/api/v1/categories":           under("data", termFields, "series_count item_count"),
	"/api/v1/categories/:slug":     shape(termFields, "series_count item_count", under("series", seriesCardFields), under("lectures", lectureRowFields)),
	"/api/v1/lectures":             shape(pageFields, under("data", lectureRowFields), under("types", termFields), under("categories", termFields)),
	"/api/v1/lectures/:slug":       shape(itemFields, "slug", under("type", termFields), under("category", termFields)),
	"/api/v1/series":               shape(pageFields, under("data", seriesCardFields)),
	"/api/v1/series/:slug":         shape(seriesCardFields, "description share_image_url first_number", under("matn", fileFields), under("exam", publicExamFields)),
	"/api/v1/series/:slug/lessons": shape(pageFields, under("data", lessonRowFields)),
	"/api/v1/series/:slug/index":   under("data", "id number"),
	"/api/v1/series/:slug/lessons/:number": shape(itemFields, "number", under("series", seriesCardFields), under("previous", lessonRowFields),
		under("next", lessonRowFields), under("exam", publicExamFields)),
	"/api/v1/exams":       under("data", publicExamFields),
	"/api/v1/exams/:slug": publicExamFields,
	"/api/v1/schedule":    shape("notices", mosqueFields, under("entries", entryFields)),
	"/api/v1/about":       shape("about_text sheikh_role_line", mosqueFields),
	"/api/v1/ask":         shape("open message intro daily_limit telegram bot_name", under("categories", "id name")),
	"/api/v1/sitemap":     under("data", "path updated_at"),
	"/api/v1/search": shape("query", under("series", "total", under("data", seriesCardFields, "matching_lessons")),
		under("lessons", "total", under("data", latestRowFields)), under("questions", "total", under("data", answerLineFields))),
	"/api/v1/public-questions":         shape(pageFields, under("data", questionFields), under("categories", termFields, "count")),
	"/api/v1/public-questions/search":  shape("total", under("data", questionFields)),
	"/api/v1/public-questions/:number": shape(questionFields, under("related", answerLineFields)),
	"/api/v1/items/:id/playback":       shape("id series_id title subtitle url duration_sec sound_is_from_video", under("audio", fileFields)),
}
