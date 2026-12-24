package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

// youTubeAnswerTime is how long an admin's request may wait for YouTube. It
// stays below HTTP_WRITE_TIMEOUT, so that the admin reads why nothing happened
// instead of a broken connection (spec 004, research R4).
const youTubeAnswerTime = 25 * time.Second

type youTubeLinkBody struct {
	URL string `json:"url" binding:"required,max=2048"`
}

type confirmMissingBody struct {
	// Expected is how many lessons the admin saw in the question.
	Expected int `json:"expected" binding:"required,min=1"`
}

type videoReviewBody struct {
	Decision content.VideoDecision `json:"decision" binding:"required"`
}

// mountYouTubeRoutes mounts what an admin asks of YouTube (spec 004). All
// groups are behind the CONTENT_MANAGEMENT boundary, and one limit counts all
// these questions together, except the check of one link.
func mountYouTubeRoutes(group, series, items *gin.RouterGroup, foundation *ContentFoundation) {
	service := foundation.service
	limited := limitedByAdmin(foundation.limiter, ratelimit.AdminYouTubePolicy())
	group.Use(answerInTime())

	group.POST("/video-checks", limitedByAdmin(foundation.limiter, ratelimit.AdminVideoCheckPolicy()), body[youTubeLinkBody](), func(c *gin.Context) {
		check, err := service.CheckLink(c.Request.Context(), bound[youTubeLinkBody](c).URL)
		answer(c, http.StatusOK, check, err)
	})
	group.POST("/playlist-previews", limited, body[youTubeLinkBody](), func(c *gin.Context) {
		preview, err := service.PreviewPlaylist(c.Request.Context(), bound[youTubeLinkBody](c).URL)
		answer(c, http.StatusOK, preview, err)
	})
	group.POST("/series-imports", limited, body[content.ImportInput](), func(c *gin.Context) {
		result, err := service.ImportPlaylist(c.Request.Context(), contentActor(c), *bound[content.ImportInput](c))
		answer(c, http.StatusCreated, result, err)
	})
	// The question of the daily check about the whole site, and its answer.
	group.GET("/missing", func(c *gin.Context) {
		question, err := service.UnfoundVideos(c.Request.Context())
		answer(c, http.StatusOK, question, err)
	})
	group.POST("/confirm-missing", limited, body[confirmMissingBody](), func(c *gin.Context) {
		hidden, err := service.ConfirmUnfound(c.Request.Context(), contentActor(c), bound[confirmMissingBody](c).Expected)
		answer(c, http.StatusOK, gin.H{"hidden": hidden}, err)
	})

	series.POST("/:id/sync", limited, answerInTime(), func(c *gin.Context) {
		result, err := service.SyncSeries(c.Request.Context(), contentActor(c), c.Param("id"))
		answer(c, http.StatusOK, result, err)
	})
	series.POST("/:id/confirm-missing", limited, answerInTime(), body[confirmMissingBody](), func(c *gin.Context) {
		hidden, err := service.ConfirmMissing(c.Request.Context(), contentActor(c), c.Param("id"), bound[confirmMissingBody](c).Expected)
		answer(c, http.StatusOK, gin.H{"hidden": hidden}, err)
	})
	// This one asks YouTube nothing, so it has no limit of its own.
	items.POST("/:id/video-review", body[videoReviewBody](), withVersion(func(c *gin.Context, version int) {
		item, err := service.ReviewVideo(c.Request.Context(), contentActor(c), c.Param("id"), version, bound[videoReviewBody](c).Decision)
		answer(c, http.StatusOK, item, err)
	}))
}

// limitedByAdmin counts for the signed-in admin, so it runs behind the boundary.
func limitedByAdmin(limiter *ratelimit.Limiter, policy ratelimit.Policy) gin.HandlerFunc {
	return limitedBy(limiter, policy, func(c *gin.Context) ratelimit.Input {
		return ratelimit.Input{ClientIP: c.ClientIP(), Identifier: c.GetString(ctxUserIDKey)}
	})
}

func answerInTime() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), youTubeAnswerTime)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// writeYouTubeProblem answers for what YouTube, or its budget, refused. It is
// false for an error that has nothing to do with it.
func writeYouTubeProblem(c *gin.Context, err error) bool {
	var imported *content.PlaylistImportedError
	var long *content.PlaylistTooLongError
	var missing *content.MissingChangedError
	switch {
	case errors.As(err, &imported):
		writeProblem(c, problem.PlaylistAlreadyImported(imported.SeriesID))
		return true
	case errors.As(err, &long):
		writeProblem(c, problem.PlaylistTooLong(long.Count))
		return true
	case errors.As(err, &missing):
		writeProblem(c, problem.MissingChanged(missing.Count))
		return true
	case errors.Is(err, content.ErrPlaylistEmpty):
		writeProblem(c, problem.PlaylistEmpty())
		return true
	case errors.Is(err, content.ErrSyncRunning):
		writeProblem(c, problem.SyncRunning())
		return true
	}
	switch youtube.OutcomeOf(err) {
	case youtube.NotFound:
		writeProblem(c, problem.PlaylistNotAvailable())
	case youtube.KeyRefused:
		writeProblem(c, problem.YouTubeNotConnected())
	case youtube.Quota:
		now := time.Now()
		if next, zoneErr := youtube.NextDay(now); zoneErr == nil {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(next.Sub(now).Seconds()))))
		}
		writeProblem(c, problem.YouTubeLimitReached())
	case youtube.SlowDown, youtube.Refused, youtube.Unavailable:
		writeProblem(c, problem.YouTubeUnavailable())
	default:
		// The time ran out after YouTube's last answer, while writing. The
		// transaction was undone.
		if !errors.Is(err, context.DeadlineExceeded) {
			return false
		}
		writeProblem(c, problem.YouTubeUnavailable())
	}
	return true
}
