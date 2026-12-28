package httpapi

import (
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
)

// The visibility sweep (spec 003, FR-006, research R2). Every address that can
// be read and is not under the admin area either has a case here, or is opened by
// a private link and has one in question_track_sweep_test.go, or is one of the
// exceptions. public_sweep_integration_test.go asks every case about
// records in every state and fails when a secret one gets out.

// publicSweepExceptions answer nothing an admin wrote. The list is kept by hand
// and does not grow without a decision.
var publicSweepExceptions = map[string]bool{
	"/healthz":                  true,
	"/readyz":                   true,
	"/api/v1/session":           true,
	"/api/v1/session/bootstrap": true,
	// The caller's own sessions: the permission sweeps refuse whoever is not signed in.
	"/api/v1/sessions": true,
}

// sweepRequest is one address to ask. A list always answers; the address of a
// record answers only when the record is public, and it then says its marker.
type sweepRequest struct {
	path string
	// secret marks the address of a record that no visitor may see.
	secret bool
	// says is a text the answer must hold, so an empty answer proves nothing.
	says string
}

// sweepRecords is what the integration test stored: series in the four states,
// each with a lesson in the four states, standalone items in the four, and
// questions in every state.
type sweepRecords struct {
	series    []sweepSeries
	lessons   []sweepLesson
	singles   []sweepSingle
	questions []sweepQuestion
}

type sweepSeries struct {
	slug   string
	marker string
	public bool
	// exam is what a visitor may know of its exam: "open", "waits" while the series
	// goes on, or nothing. Every one of them has an exam that an admin wrote.
	exam string
}

// examAnswer is what a page of this series says about its exam.
func (s sweepSeries) examAnswer() string {
	if s.exam == "" {
		return `"exam":null`
	}
	return `"exam":{"series":{"title":"` + s.marker + `"`
}

type sweepLesson struct {
	id     string
	series sweepSeries
	number int
	marker string
	public bool
}

// sweepSingle is a standalone item.
type sweepSingle struct {
	id     string
	slug   string
	marker string
	public bool
}

// sweepQuestion is a question with the number that it has, or would get.
type sweepQuestion struct {
	number int
	marker string
	public bool
}

func seriesPath(slug string) string { return "/api/v1/series/" + url.PathEscape(slug) }

// everySeries asks one address per series, which must show what want returns.
func everySeries(suffix string, want func(sweepRecords, sweepSeries) string) func(sweepRecords) []sweepRequest {
	return func(records sweepRecords) []sweepRequest {
		var requests []sweepRequest
		for _, series := range records.series {
			requests = append(requests, sweepRequest{path: seriesPath(series.slug) + suffix, secret: !series.public, says: want(records, series)})
		}
		return requests
	}
}

func seriesMarker(_ sweepRecords, series sweepSeries) string { return series.marker }

func lessonMarker(records sweepRecords, series sweepSeries) string {
	for _, lesson := range records.lessons {
		if lesson.public && lesson.series == series {
			return lesson.marker
		}
	}
	return ""
}

// publicSweepCases has the requests of every public read. A new route adds its
// own here, in the commit that mounts it.
var publicSweepCases = map[string]func(sweepRecords) []sweepRequest{
	"/api/v1/site-settings": func(sweepRecords) []sweepRequest {
		return []sweepRequest{{path: "/api/v1/site-settings", says: "site_name"}}
	},
	"/api/v1/home": func(sweepRecords) []sweepRequest {
		return []sweepRequest{{path: "/api/v1/home", says: "PUBLIC-مفردة"}, {path: "/api/v1/home", says: "PUBLIC-درس"},
			{path: "/api/v1/home", says: "PUBLIC-موعد"}, {path: "/api/v1/home", says: "PUBLIC-بث"}, {path: "/api/v1/home", says: "PUBLIC-سؤال"}}
	},
	"/api/v1/live": func(sweepRecords) []sweepRequest {
		return []sweepRequest{{path: "/api/v1/live", says: "PUBLIC-بث"}}
	},
	"/api/v1/categories": func(sweepRecords) []sweepRequest {
		return []sweepRequest{{path: "/api/v1/categories", says: "PUBLIC-"}}
	},
	"/api/v1/categories/:slug": func(sweepRecords) []sweepRequest {
		path := func(name string) string { return "/api/v1/categories/" + url.PathEscape(name) }
		return []sweepRequest{
			{path: path("PUBLIC-علم"), says: "PUBLIC-سلسلة"},
			{path: path("PUBLIC-علم"), says: "PUBLIC-مفردة"},
			{path: path("SECRET-علم"), secret: true},
		}
	},
	"/api/v1/lectures": func(sweepRecords) []sweepRequest {
		var requests []sweepRequest
		for _, query := range []string{"", "?type=" + url.QueryEscape("PUBLIC-نوع"), "?category=" + url.QueryEscape("PUBLIC-علم"), "?page=1"} {
			requests = append(requests, sweepRequest{path: "/api/v1/lectures" + query, says: "PUBLIC-مفردة"})
		}
		// A filter that names what is secret finds nothing, and does not repeat its name.
		for _, query := range []string{"?type=" + url.QueryEscape("SECRET-نوع"), "?category=" + url.QueryEscape("SECRET-علم")} {
			requests = append(requests, sweepRequest{path: "/api/v1/lectures" + query, says: `"data":[]`})
		}
		return requests
	},
	"/api/v1/lectures/:slug": func(records sweepRecords) []sweepRequest {
		var requests []sweepRequest
		for _, single := range records.singles {
			requests = append(requests, sweepRequest{path: "/api/v1/lectures/" + url.PathEscape(single.slug), secret: !single.public, says: single.marker})
		}
		return requests
	},
	"/api/v1/series": func(sweepRecords) []sweepRequest {
		var requests []sweepRequest
		for _, query := range []string{"", "?sort=title", "?sort=latest", "?status=ongoing", "?category=" + url.QueryEscape("PUBLIC-علم"), "?page=1"} {
			requests = append(requests, sweepRequest{path: "/api/v1/series" + query, says: "PUBLIC-"})
		}
		return requests
	},
	"/api/v1/series/:slug": func(records sweepRecords) []sweepRequest {
		requests := everySeries("", seriesMarker)(records)
		return append(requests, everySeries("", func(_ sweepRecords, series sweepSeries) string { return series.examAnswer() })(records)...)
	},
	"/api/v1/series/:slug/lessons": everySeries("/lessons?order=newest", lessonMarker),
	"/api/v1/series/:slug/index":   everySeries("/index", func(sweepRecords, sweepSeries) string { return `"number"` }),
	"/api/v1/series/:slug/lessons/:number": func(records sweepRecords) []sweepRequest {
		var requests []sweepRequest
		for _, lesson := range records.lessons {
			requests = append(requests,
				sweepRequest{path: seriesPath(lesson.series.slug) + "/lessons/" + strconv.Itoa(lesson.number), secret: !lesson.public, says: lesson.marker},
				sweepRequest{path: seriesPath(lesson.series.slug) + "/lessons/" + strconv.Itoa(lesson.number), secret: !lesson.public, says: lesson.series.examAnswer()},
				sweepRequest{path: seriesPath(lesson.series.slug) + "/lessons?around=" + strconv.Itoa(lesson.number), secret: !lesson.public, says: lesson.marker},
			)
		}
		return requests
	},
	// Only what is open now is listed; the page of an exam that waits for the end of its series is there.
	"/api/v1/exams": func(records sweepRecords) []sweepRequest {
		var requests []sweepRequest
		for _, series := range records.series {
			if series.exam == "open" {
				requests = append(requests, sweepRequest{path: "/api/v1/exams", says: series.slug})
			}
		}
		return requests
	},
	"/api/v1/exams/:slug": func(records sweepRecords) []sweepRequest {
		var requests []sweepRequest
		for _, series := range records.series {
			says := map[string]string{"open": `"open":true`, "waits": `"open":false`}[series.exam]
			requests = append(requests, sweepRequest{path: "/api/v1/exams/" + url.PathEscape(series.slug), secret: series.exam == "", says: says})
		}
		return requests
	},
	"/api/v1/schedule": func(sweepRecords) []sweepRequest {
		return []sweepRequest{
			{path: "/api/v1/schedule", says: `"slug":"PUBLIC-سلسلة-published"`},
			{path: "/api/v1/schedule", says: `"notices":["PUBLIC-تنبيه"]`},
			{path: "/api/v1/schedule", says: "PUBLIC-موعد draft"},
		}
	},
	"/api/v1/about": func(sweepRecords) []sweepRequest {
		return []sweepRequest{{path: "/api/v1/about", says: `{"about_text":null,"sheikh_role_line":null,"mosque":null}`}}
	},
	"/api/v1/ask": func(sweepRecords) []sweepRequest {
		return []sweepRequest{{path: "/api/v1/ask", says: `{"open":false,"message":null,"intro":null,"daily_limit":2,"telegram":false,"bot_name":null,"categories":[{"id":"`}, {path: "/api/v1/ask", says: `","name":"PUBLIC-علم"}]}`}}
	},
	"/api/v1/public-questions": func(sweepRecords) []sweepRequest {
		path := func(category string) string { return "/api/v1/public-questions?category=" + url.QueryEscape(category) }
		return []sweepRequest{
			{path: "/api/v1/public-questions", says: `],"total":2,"page":1`},
			{path: path(""), says: `"categories":[{"name":"PUBLIC-علم","slug":"PUBLIC-علم","count":2}]`},
			{path: path("PUBLIC-علم"), says: "PUBLIC-سؤال"},
			{path: path("SECRET-علم"), says: `"data":[],"total":0`},
		}
	},
	"/api/v1/public-questions/search": func(sweepRecords) []sweepRequest {
		path := func(query, category string) string {
			return "/api/v1/public-questions/search?q=" + url.QueryEscape(query) + "&category=" + url.QueryEscape(category)
		}
		return []sweepRequest{
			{path: path("سؤال", ""), says: `"total":2,"data":[{"number":`},
			{path: path("رد الشيخ", "PUBLIC-علم"), says: "PUBLIC-سؤال"},
			{path: path("سؤال", "SECRET-علم"), says: `{"total":0,"data":[]}`},
			{path: path("secret", ""), says: `{"total":0,"data":[]}`},
			// What the askers of the published ones wrote themselves.
			{path: path("كلام السائل", ""), says: `{"total":0,"data":[]}`},
		}
	},
	"/api/v1/public-questions/:number": func(records sweepRecords) []sweepRequest {
		var requests []sweepRequest
		for _, question := range records.questions {
			requests = append(requests, sweepRequest{path: "/api/v1/public-questions/" + strconv.Itoa(question.number), secret: !question.public, says: question.marker})
		}
		return requests
	},
	"/api/v1/sitemap": func(sweepRecords) []sweepRequest {
		escaped := func(path string) string { return `"path":"` + path + `"` }
		return []sweepRequest{
			{path: "/api/v1/sitemap", says: escaped("/category/" + url.PathEscape("PUBLIC-علم"))},
			{path: "/api/v1/sitemap", says: escaped("/series/" + url.PathEscape("PUBLIC-سلسلة-published"))},
			{path: "/api/v1/sitemap", says: escaped("/series/" + url.PathEscape("PUBLIC-سلسلة-published") + "/2")},
			{path: "/api/v1/sitemap", says: escaped("/exams/" + url.PathEscape("PUBLIC-سلسلة-published"))},
			{path: "/api/v1/sitemap", says: escaped("/lectures/" + url.PathEscape("PUBLIC-مفردة-published"))},
		}
	},
	"/api/v1/search": func(sweepRecords) []sweepRequest {
		path := func(query string) string { return "/api/v1/search?q=" + url.QueryEscape(query) }
		return []sweepRequest{
			{path: path("سلسلة"), says: "PUBLIC-سلسلة"},
			{path: path("درس"), says: "PUBLIC-درس"},
			{path: path("مفردة"), says: "PUBLIC-مفردة"},
			// Words of descriptions, which every record has.
			{path: path("وصف"), says: "PUBLIC-سلسلة"},
			{path: path("شرح"), says: "PUBLIC-مفردة"},
			{path: path("رد الشيخ"), says: `"questions":{"total":2,"data":[{"number":`},
			// Words that only secret records have find nothing and count nothing.
			{path: path("secret"), says: `"series":{"total":0,"data":[]},"lessons":{"total":0,"data":[]},"questions":{"total":0,"data":[]}`},
			{path: path("hidden"), says: `"series":{"total":0,"data":[]},"lessons":{"total":0,"data":[]},"questions":{"total":0,"data":[]}`},
			{path: path("كلام السائل"), says: `"series":{"total":0,"data":[]},"lessons":{"total":0,"data":[]},"questions":{"total":0,"data":[]}`},
			// Words that only exams have.
			{path: path("سؤال تجريبي"), says: `"series":{"total":0,"data":[]},"lessons":{"total":0,"data":[]},"questions":{"total":0,"data":[]}`},
		}
	},
	"/api/v1/items/:id/playback": func(records sweepRecords) []sweepRequest {
		var requests []sweepRequest
		for _, lesson := range records.lessons {
			requests = append(requests, sweepRequest{path: playbackPath(lesson.id), secret: !lesson.public, says: lesson.marker})
		}
		for _, single := range records.singles {
			requests = append(requests, sweepRequest{path: playbackPath(single.id), secret: !single.public, says: single.marker})
		}
		return requests
	},
}

func playbackPath(id string) string { return "/api/v1/items/" + id + "/playback" }

// unsweptReads are the readable addresses that neither the cases nor the
// exceptions name. It does not ask how a route is classified, so one that is
// forgotten, or marked as something else than anonymous, is found too. Routes under
// /me have a sweep of their own, which fails for one that it does not know.
func unsweptReads(r *gin.Engine) []string {
	var unswept []string
	for _, route := range r.Routes() {
		if route.Method != http.MethodGet || isAdminRoute(route.Path) || isStudentRoute(route.Path) || publicSweepExceptions[route.Path] {
			continue
		}
		if publicSweepCases[route.Path] == nil && trackingReads[route.Path] == nil {
			unswept = append(unswept, route.Path)
		}
	}
	sort.Strings(unswept)
	return unswept
}

func TestPublicSweepCoversEveryReadableAddress(t *testing.T) {
	r, _ := authzRouter(t, fixedPrincipals{})
	if unswept := unsweptReads(r); len(unswept) > 0 {
		t.Fatalf("these addresses can be read and are not swept: %v", unswept)
	}
	mounted := make(map[string]bool)
	for _, route := range r.Routes() {
		if route.Method == http.MethodGet {
			mounted[route.Path] = true
		}
	}
	for path := range publicSweepCases {
		if !mounted[path] || isAdminRoute(path) || publicSweepExceptions[path] {
			t.Errorf("the sweep has a case for %s, which is not a public address", path)
		}
	}
	for path := range publicSweepExceptions {
		if !mounted[path] {
			t.Errorf("the exception %s is not mounted", path)
		}
	}

	// A route nobody thought of must be named.
	r.GET("/api/v1/forgotten", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	if unswept := unsweptReads(r); !reflect.DeepEqual(unswept, []string{"/api/v1/forgotten"}) {
		t.Fatalf("a forgotten address was not found: %v", unswept)
	}
}
