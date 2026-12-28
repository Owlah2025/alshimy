package httpapi

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/publicsite"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
	"github.com/Owlah2025/alshimy/backend/internal/schedule"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
)

// PublicFoundation is what any visitor may read (spec 003).
type PublicFoundation struct {
	store    *publicsite.Store
	schedule *schedule.Service
	settings *settings.Service
	live     *live.Service
	promos   *live.Promos
	limiter  *ratelimit.Limiter
}

func NewPublicFoundation(store *publicsite.Store, week *schedule.Service, site *settings.Service, stream *live.Service, promos *live.Promos, limiter *ratelimit.Limiter) (*PublicFoundation, error) {
	foundation := &PublicFoundation{store: store, schedule: week, settings: site, live: stream, promos: promos, limiter: limiter}
	if !foundation.complete() {
		return nil, errors.New("the public reads require a store, the schedule, the settings, the live stream, the announcements and a rate limiter")
	}
	return foundation, nil
}

func (f *PublicFoundation) complete() bool {
	return f != nil && f.store != nil && f.schedule != nil && f.settings != nil && f.live != nil && f.promos != nil && f.limiter != nil
}

// WithPublicFoundation mounts the public reads.
func WithPublicFoundation(foundation *PublicFoundation) RouterOption {
	return func(options *routerOptions) error {
		if !foundation.complete() {
			return fmt.Errorf("complete public foundation is required")
		}
		if options.public != nil {
			return fmt.Errorf("public foundation is already configured")
		}
		options.public = foundation
		return nil
	}
}

// publicRequest is all that a public read may know of its request. It has no
// header and no cookie, so the answer cannot depend on who is asking (FR-039).
type publicRequest struct {
	param func(name string) string
	query url.Values
}

// Param and Query replace what no address holds and PostgreSQL refuses, broken
// UTF-8 and NUL, so such an address is an unknown one and not a server error.
func (r publicRequest) Param(name string) string { return storable(r.param(name)) }
func (r publicRequest) Query(name string) string { return storable(r.query.Get(name)) }

func storable(value string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(value, "�"), "\x00", "�")
}

// publicRead mounts one GET route for anyone. The answer is never stored, so a
// record an admin hides is gone on the next load (FR-004), and a record that is
// missing, a draft, hidden or deleted has one and the same answer (FR-002).
func publicRead[T any](v1 gin.IRoutes, path string, read func(ctx context.Context, request publicRequest) (T, error)) {
	v1.GET(path, func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		value, err := read(c.Request.Context(), publicRequest{param: c.Param, query: c.Request.URL.Query()})
		switch {
		case errors.Is(err, publicsite.ErrNotFound):
			writeProblem(c, problem.NotFound())
		case err != nil:
			writeProblem(c, problem.Internal(requestid.FromContext(c.Request.Context())))
		default:
			c.JSON(http.StatusOK, value)
		}
	})
}

// limited lets a request through while its visitor is inside the policy. The key
// is the visitor's address, so a page must ask from the browser: the web server
// has one address for everyone (research R7).
func (f *PublicFoundation) limited(policy ratelimit.Policy) gin.HandlerFunc {
	return limitedBy(f.limiter, policy, func(c *gin.Context) ratelimit.Input {
		return ratelimit.Input{ClientIP: c.ClientIP()}
	})
}

func limitedBy(limiter *ratelimit.Limiter, policy ratelimit.Policy, input func(c *gin.Context) ratelimit.Input) gin.HandlerFunc {
	return func(c *gin.Context) {
		decision := limiter.Decide(c.Request.Context(), policy, input(c))
		c.Set(limiterOutcomeContextKey, string(decision.Outcome))
		switch decision.Outcome {
		case ratelimit.OutcomeAllowed, ratelimit.OutcomeFallbackAllowed:
			c.Next()
		case ratelimit.OutcomeDenied, ratelimit.OutcomeFallbackDenied:
			c.Header("Cache-Control", "no-store")
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(decision.RetryAfter.Seconds()))))
			writeProblem(c, problem.RateLimited())
		default:
			c.Header("Cache-Control", "no-store")
			writeProblem(c, problem.RateLimitingUnavailable())
		}
	}
}

var (
	pageFormat         = regexp.MustCompile(`^[1-9][0-9]{0,5}$`)
	lessonNumberFormat = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})$`)
	questionNumber     = regexp.MustCompile(`^[1-9][0-9]{0,8}$`)
)

// page is the asked page of a list, the first one when none is asked.
func (r publicRequest) page() (int, error) {
	value := r.Query("page")
	if value == "" {
		return 1, nil
	}
	return wholeNumber(pageFormat, value)
}

// wholeNumber reads a number in its one spelling: 03 is not lesson 3.
func wholeNumber(format *regexp.Regexp, value string) (int, error) {
	if !format.MatchString(value) {
		return 0, publicsite.ErrNotFound
	}
	return strconv.Atoi(value)
}

type playbackAnswer struct {
	publicsite.Playback
	URL string `json:"url"`
}

type sitemapAddress struct {
	Path      string    `json:"path"`
	UpdatedAt time.Time `json:"updated_at"`
}

// aboutAnswer is what an admin has filled of the about page; the rest is null and
// has no place on the page (FR-040).
type aboutAnswer struct {
	Text     *string          `json:"about_text"`
	RoleLine *string          `json:"sheikh_role_line"`
	Mosque   *settings.Mosque `json:"mosque"`
}

// pagePath is the address of a record's page on the site (contracts/ui-routes.md).
// Its Arabic name is escaped, as the site's own links are.
func pagePath(page publicsite.Page) string {
	switch {
	case page.SeriesSlug != nil && page.Number != nil:
		return "/series/" + url.PathEscape(*page.SeriesSlug) + "/" + strconv.Itoa(*page.Number)
	case page.SeriesSlug != nil:
		return "/series/" + url.PathEscape(*page.SeriesSlug)
	case page.Slug != nil:
		return "/lectures/" + url.PathEscape(*page.Slug)
	default:
		return ""
	}
}

// questionPath is the address of a published question. Its number is what counts:
// the page leads an address with other words to this one.
func questionPath(question publicsite.AnsweredQuestion) string {
	return "/qa/" + strconv.FormatInt(question.Number, 10) + "-" + url.PathEscape(question.Slug)
}

// hero is what opens the front page while nobody is live: the announcement of
// today, then the series (BR-L1).
func hero(promo *live.PublicPromo, series *publicsite.HeroSeries) any {
	switch {
	case promo != nil:
		return promoHero{Kind: "promo", PublicPromo: *promo}
	case series != nil:
		return gin.H{"kind": "series", "series": series}
	default:
		return gin.H{"kind": "none"}
	}
}

type promoHero struct {
	Kind string `json:"kind"`
	live.PublicPromo
}

// mountPublicRoutes mounts the public reads of contracts/http-api.md. A new one
// needs a case in public_sweep_test.go, which fails without it.
func mountPublicRoutes(v1 *gin.RouterGroup, foundation *PublicFoundation) {
	store := foundation.store

	publicRead(v1, "/home", func(ctx context.Context, _ publicRequest) (gin.H, error) {
		home, err := store.Home(ctx)
		if err != nil {
			return nil, err
		}
		stream, err := foundation.live.Current(ctx)
		if err != nil {
			return nil, err
		}
		promo, err := foundation.promos.Current(ctx)
		if err != nil {
			return nil, err
		}
		week, err := foundation.schedule.Week(ctx)
		return gin.H{
			"live": stream, "hero": hero(promo, home.Hero), "ongoing_series": home.Ongoing, "latest": home.Latest, "week": week, "categories": home.Categories,
			"questions": home.Questions,
		}, err
	})
	mountPublicLive(v1, foundation.live)
	publicRead(v1, "/categories", func(ctx context.Context, _ publicRequest) (gin.H, error) {
		categories, err := store.Categories(ctx)
		return gin.H{"data": categories}, err
	})
	publicRead(v1, "/categories/:slug", func(ctx context.Context, r publicRequest) (publicsite.Category, error) {
		return store.Category(ctx, r.Param("slug"))
	})
	publicRead(v1, "/lectures", func(ctx context.Context, r publicRequest) (publicsite.Lectures, error) {
		page, err := r.page()
		if err != nil {
			return publicsite.Lectures{}, err
		}
		return store.ListLectures(ctx, publicsite.LecturesQuery{Type: r.Query("type"), Category: r.Query("category"), Page: page})
	})
	publicRead(v1, "/lectures/:slug", func(ctx context.Context, r publicRequest) (publicsite.Lecture, error) {
		return store.Lecture(ctx, r.Param("slug"))
	})
	publicRead(v1, "/series", func(ctx context.Context, r publicRequest) (publicsite.List[publicsite.SeriesCard], error) {
		page, err := r.page()
		if err != nil {
			return publicsite.List[publicsite.SeriesCard]{}, err
		}
		return store.ListSeries(ctx, publicsite.SeriesQuery{
			Category: r.Query("category"), Status: r.Query("status"), Sort: r.Query("sort"), Page: page,
		})
	})
	publicRead(v1, "/series/:slug", func(ctx context.Context, r publicRequest) (publicsite.SeriesHeader, error) {
		return store.Series(ctx, r.Param("slug"))
	})
	publicRead(v1, "/series/:slug/lessons", func(ctx context.Context, r publicRequest) (publicsite.List[publicsite.LessonRow], error) {
		var lessons publicsite.List[publicsite.LessonRow]
		query := publicsite.LessonsQuery{Order: r.Query("order")}
		var err error
		if around := r.Query("around"); around != "" {
			number, err := wholeNumber(lessonNumberFormat, around)
			if err != nil {
				return lessons, err
			}
			query.Around = &number
		} else if query.Page, err = r.page(); err != nil {
			return lessons, err
		}
		return store.Lessons(ctx, r.Param("slug"), query)
	})
	publicRead(v1, "/series/:slug/index", func(ctx context.Context, r publicRequest) (gin.H, error) {
		numbers, err := store.Index(ctx, r.Param("slug"))
		return gin.H{"data": numbers}, err
	})
	publicRead(v1, "/series/:slug/lessons/:number", func(ctx context.Context, r publicRequest) (publicsite.Lesson, error) {
		number, err := wholeNumber(lessonNumberFormat, r.Param("number"))
		if err != nil {
			return publicsite.Lesson{}, err
		}
		return store.Lesson(ctx, r.Param("slug"), number)
	})
	publicRead(v1, "/exams", func(ctx context.Context, _ publicRequest) (gin.H, error) {
		exams, err := store.Exams(ctx)
		return gin.H{"data": exams}, err
	})
	publicRead(v1, "/exams/:slug", func(ctx context.Context, r publicRequest) (publicsite.Exam, error) {
		return store.Exam(ctx, r.Param("slug"))
	})
	publicRead(v1, "/schedule", func(ctx context.Context, _ publicRequest) (gin.H, error) {
		week, err := foundation.schedule.Week(ctx)
		if err != nil {
			return nil, err
		}
		notices := []string{}
		for _, lesson := range week {
			if lesson.Notice != nil {
				notices = append(notices, *lesson.Notice)
			}
		}
		site, err := foundation.settings.Get(ctx)
		return gin.H{"mosque": site.Mosque(), "notices": notices, "entries": week}, err
	})
	publicRead(v1, "/about", func(ctx context.Context, _ publicRequest) (aboutAnswer, error) {
		site, err := foundation.settings.Get(ctx)
		answer := aboutAnswer{RoleLine: site.SheikhRoleLine, Mosque: site.Mosque()}
		if site.AboutText != "" {
			answer.Text = &site.AboutText
		}
		return answer, err
	})
	searching := v1.Group("", foundation.limited(ratelimit.PublicSearchPolicy()))
	publicRead(searching, "/search", func(ctx context.Context, r publicRequest) (publicsite.Search, error) {
		return store.Search(ctx, r.Query("q"))
	})
	publicRead(v1, "/public-questions", func(ctx context.Context, r publicRequest) (publicsite.Questions, error) {
		page, err := r.page()
		if err != nil {
			return publicsite.Questions{}, err
		}
		return store.ListQuestions(ctx, r.Query("category"), page)
	})
	publicRead(searching, "/public-questions/search", func(ctx context.Context, r publicRequest) (publicsite.Results[publicsite.Question], error) {
		return store.FindQuestions(ctx, r.Query("q"), r.Query("category"))
	})
	publicRead(v1, "/public-questions/:number", func(ctx context.Context, r publicRequest) (publicsite.QuestionPage, error) {
		number, err := wholeNumber(questionNumber, r.Param("number"))
		if err != nil {
			return publicsite.QuestionPage{}, err
		}
		return store.Question(ctx, int64(number))
	})
	publicRead(v1, "/sitemap", func(ctx context.Context, _ publicRequest) (gin.H, error) {
		pages, err := store.Sitemap(ctx)
		addresses := []sitemapAddress{}
		for _, page := range pages {
			path := pagePath(page.Page)
			switch {
			case page.Category != nil:
				path = "/category/" + url.PathEscape(*page.Category)
			case page.Exam != nil:
				path = "/exams/" + url.PathEscape(*page.Exam)
			}
			addresses = append(addresses, sitemapAddress{Path: path, UpdatedAt: page.UpdatedAt.UTC()})
		}
		if err != nil {
			return nil, err
		}
		answered, err := store.QuestionAddresses(ctx)
		for _, question := range answered {
			addresses = append(addresses, sitemapAddress{Path: questionPath(question), UpdatedAt: question.UpdatedAt.UTC()})
		}
		return gin.H{"data": addresses}, err
	})
	publicRead(v1, "/items/:id/playback", func(ctx context.Context, r publicRequest) (playbackAnswer, error) {
		playback, err := store.Playback(ctx, r.Param("id"))
		return playbackAnswer{Playback: playback, URL: pagePath(playback.Page)}, err
	})
}
