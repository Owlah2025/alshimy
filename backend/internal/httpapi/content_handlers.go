package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/problem"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
	"github.com/Owlah2025/alshimy/backend/internal/requestid"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
)

const contentRequestBodyLimit int64 = 64 * 1024

// ContentFoundation is the content admin exposed to HTTP (specs 002 and 004).
type ContentFoundation struct {
	service *content.Service
	limiter *ratelimit.Limiter
}

func NewContentFoundation(service *content.Service, limiter *ratelimit.Limiter) (*ContentFoundation, error) {
	if service == nil || limiter == nil {
		return nil, errors.New("the content service and a rate limiter are required")
	}
	return &ContentFoundation{service: service, limiter: limiter}, nil
}

// WithContentFoundation mounts the content admin routes.
func WithContentFoundation(foundation *ContentFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil || foundation.service == nil || foundation.limiter == nil {
			return fmt.Errorf("complete content foundation is required")
		}
		if options.content != nil {
			return fmt.Errorf("content foundation is already configured")
		}
		options.content = foundation
		return nil
	}
}

type contentHandlers struct{ service *content.Service }

type contentStateBody struct {
	State        content.State `json:"state" binding:"required,oneof=draft published hidden"`
	HiddenReason string        `json:"hidden_reason" binding:"omitempty,oneof=manual"`
}

type contentOrderBody struct {
	IDs []string `json:"ids" binding:"required,max=1000,dive,uuid"`
}

type lessonSwapBody struct {
	A content.VersionedID `json:"a"`
	B content.VersionedID `json:"b"`
}

func body[T any]() gin.HandlerFunc {
	return strictJSONMiddleware(func() any { return new(T) }, contentRequestBodyLimit)
}

func bound[T any](c *gin.Context) *T { return c.MustGet(strictJSONBodyContextKey).(*T) }

// mountContentRoutes mounts the content admin (contracts/http-api.md) behind
// the CONTENT_MANAGEMENT boundary.
func mountContentRoutes(admin *gin.RouterGroup, foundation *ContentFoundation, boundary adminBoundary) {
	h := &contentHandlers{service: foundation.service}
	group := func(path string) *gin.RouterGroup {
		group := boundary.group(admin, path, identity.CapContentManagement)
		group.Use(seenByCaller())
		return group
	}

	mountVocabulary(group("/categories"), h.service, content.Categories)
	mountVocabulary(group("/item-types"), h.service, content.ItemTypes)

	series := group("/series")
	series.GET("", h.listSeries)
	series.POST("", body[content.SeriesInput](), h.createSeries)
	series.GET("/:id", h.getSeries)
	series.PATCH("/:id", body[content.SeriesInput](), h.updateSeries)
	series.POST("/:id/state", body[contentStateBody](), h.setSeriesState)
	series.DELETE("/:id", h.deleteSeries)
	series.POST("/:id/restore", h.restoreSeries)
	series.POST("/:id/lessons", body[content.ItemInput](), h.createLesson)
	series.POST("/:id/lessons/swap", body[lessonSwapBody](), h.swapLessons)

	items := group("/items")
	items.GET("", h.listItems)
	items.POST("", body[content.ItemInput](), h.createItem)
	items.GET("/:id", h.getItem)
	items.PATCH("/:id", body[content.ItemInput](), h.updateItem)
	items.POST("/:id/state", body[contentStateBody](), h.setItemState)
	items.DELETE("/:id", h.deleteItem)
	items.POST("/:id/restore", h.restoreItem)
	items.DELETE("/:id/video-upload/:assetID", h.removeVideoUpload)
	items.POST("/:id/video-upload/:assetID/acceptance", h.acceptVideoUpload)
	items.POST("/:id/attachments", body[content.AttachmentInput](), h.addAttachment)
	items.POST("/:id/attachments/order", body[contentOrderBody](), h.orderAttachments)

	attachments := group("/attachments")
	attachments.PATCH("/:id", body[content.AttachmentInput](), h.renameAttachment)
	attachments.DELETE("/:id", h.removeAttachment)

	group("/video-uploads").GET("", h.listVideoUploads)
	group("/trash").GET("", h.listTrash)

	mountYouTubeRoutes(group("/youtube"), series, items, foundation)
}

func mountVocabulary(group *gin.RouterGroup, service *content.Service, vocabulary content.Vocabulary) {
	group.GET("", func(c *gin.Context) {
		terms, err := service.ListTerms(c.Request.Context(), vocabulary)
		answer(c, http.StatusOK, gin.H{"data": terms}, err)
	})
	group.POST("", body[content.TermInput](), func(c *gin.Context) {
		term, err := service.CreateTerm(c.Request.Context(), contentActor(c), vocabulary, *bound[content.TermInput](c))
		answer(c, http.StatusCreated, term, err)
	})
	group.PATCH("/:id", body[content.TermInput](), withVersion(func(c *gin.Context, version int) {
		term, err := service.UpdateTerm(c.Request.Context(), contentActor(c), vocabulary, c.Param("id"), version, *bound[content.TermInput](c))
		answer(c, http.StatusOK, term, err)
	}))
	group.DELETE("/:id", withVersion(func(c *gin.Context, version int) {
		answerEmpty(c, service.DeleteTerm(c.Request.Context(), contentActor(c), vocabulary, c.Param("id"), version))
	}))
	group.POST("/order", body[contentOrderBody](), func(c *gin.Context) {
		terms, err := service.OrderTerms(c.Request.Context(), contentActor(c), vocabulary, bound[contentOrderBody](c).IDs)
		answer(c, http.StatusOK, gin.H{"data": terms}, err)
	})
}

func (h *contentHandlers) listSeries(c *gin.Context) {
	series, err := h.service.ListSeries(c.Request.Context(), content.SeriesFilter{
		State: c.Query("state"), CategoryID: c.Query("category"), Query: c.Query("q"),
	})
	answer(c, http.StatusOK, gin.H{"data": series}, err)
}

func (h *contentHandlers) createSeries(c *gin.Context) {
	series, err := h.service.CreateSeries(c.Request.Context(), contentActor(c), *bound[content.SeriesInput](c))
	answer(c, http.StatusCreated, series, err)
}

func (h *contentHandlers) getSeries(c *gin.Context) {
	series, err := h.service.GetSeries(c.Request.Context(), c.Param("id"))
	answer(c, http.StatusOK, series, err)
}

func (h *contentHandlers) updateSeries(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		series, err := h.service.UpdateSeries(c.Request.Context(), contentActor(c), c.Param("id"), version, *bound[content.SeriesInput](c))
		answer(c, http.StatusOK, series, err)
	})(c)
}

func (h *contentHandlers) setSeriesState(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		series, err := h.service.SetSeriesState(c.Request.Context(), contentActor(c), c.Param("id"), version, bound[contentStateBody](c).State)
		answer(c, http.StatusOK, series, err)
	})(c)
}

func (h *contentHandlers) deleteSeries(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		answerEmpty(c, h.service.DeleteSeries(c.Request.Context(), contentActor(c), c.Param("id"), version))
	})(c)
}

func (h *contentHandlers) restoreSeries(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		series, err := h.service.RestoreSeries(c.Request.Context(), contentActor(c), c.Param("id"), version)
		answer(c, http.StatusOK, series, err)
	})(c)
}

func (h *contentHandlers) createLesson(c *gin.Context) {
	item, err := h.service.CreateLesson(c.Request.Context(), contentActor(c), c.Param("id"), *bound[content.ItemInput](c))
	answer(c, http.StatusCreated, item, err)
}

func (h *contentHandlers) swapLessons(c *gin.Context) {
	swap := bound[lessonSwapBody](c)
	series, err := h.service.SwapLessons(c.Request.Context(), contentActor(c), c.Param("id"), swap.A, swap.B)
	answer(c, http.StatusOK, series, err)
}

func (h *contentHandlers) listItems(c *gin.Context) {
	// Lessons are listed with their series; this list holds standalone items.
	if kind := c.Query("kind"); kind != "" && kind != "standalone" {
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "INVALID_VALUE", Location: problem.LocationQuery, Parameter: "kind",
		}))
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	page = min(max(page, 1), 100000)
	items, total, err := h.service.ListStandalone(c.Request.Context(), content.ItemFilter{
		ItemTypeID: c.Query("type"), CategoryID: c.Query("category"), State: c.Query("state"), Page: page,
	})
	answer(c, http.StatusOK, gin.H{"data": items, "total": total, "page": page, "page_size": content.ItemPageSize}, err)
}

func (h *contentHandlers) createItem(c *gin.Context) {
	item, err := h.service.CreateStandalone(c.Request.Context(), contentActor(c), *bound[content.ItemInput](c))
	answer(c, http.StatusCreated, item, err)
}

func (h *contentHandlers) getItem(c *gin.Context) {
	item, err := h.service.GetItem(c.Request.Context(), c.Param("id"))
	answer(c, http.StatusOK, item, err)
}

func (h *contentHandlers) updateItem(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		item, err := h.service.UpdateItem(c.Request.Context(), contentActor(c), c.Param("id"), version, *bound[content.ItemInput](c))
		answer(c, http.StatusOK, item, err)
	})(c)
}

func (h *contentHandlers) setItemState(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		item, err := h.service.SetItemState(c.Request.Context(), contentActor(c), c.Param("id"), version, bound[contentStateBody](c).State)
		answer(c, http.StatusOK, item, err)
	})(c)
}

func (h *contentHandlers) deleteItem(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		answerEmpty(c, h.service.DeleteItem(c.Request.Context(), contentActor(c), c.Param("id"), version))
	})(c)
}

func (h *contentHandlers) restoreItem(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		item, err := h.service.RestoreItem(c.Request.Context(), contentActor(c), c.Param("id"), version)
		answer(c, http.StatusOK, item, err)
	})(c)
}

func (h *contentHandlers) addAttachment(c *gin.Context) {
	item, err := h.service.AddAttachment(c.Request.Context(), contentActor(c), c.Param("id"), *bound[content.AttachmentInput](c))
	answer(c, http.StatusCreated, item, err)
}

func (h *contentHandlers) orderAttachments(c *gin.Context) {
	item, err := h.service.OrderAttachments(c.Request.Context(), contentActor(c), c.Param("id"), bound[contentOrderBody](c).IDs)
	answer(c, http.StatusOK, item, err)
}

func (h *contentHandlers) renameAttachment(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		item, err := h.service.RenameAttachment(c.Request.Context(), contentActor(c), c.Param("id"), version, *bound[content.AttachmentInput](c))
		answer(c, http.StatusOK, item, err)
	})(c)
}

func (h *contentHandlers) removeAttachment(c *gin.Context) {
	withVersion(func(c *gin.Context, version int) {
		answerEmpty(c, h.service.RemoveAttachment(c.Request.Context(), contentActor(c), c.Param("id"), version))
	})(c)
}

// listVideoUploads answers the page that asks by itself while a film is on its
// way (005): one request for the tables and an open lesson.
func (h *contentHandlers) listVideoUploads(c *gin.Context) {
	uploads, err := h.service.VideoUploads(c.Request.Context())
	answer(c, http.StatusOK, gin.H{"data": uploads}, err)
}

func (h *contentHandlers) removeVideoUpload(c *gin.Context) {
	answerEmpty(c, h.service.RemoveVideoUpload(c.Request.Context(), contentActor(c), c.Param("id"), c.Param("assetID")))
}

func (h *contentHandlers) acceptVideoUpload(c *gin.Context) {
	item, err := h.service.AcceptVideoUpload(c.Request.Context(), contentActor(c), c.Param("id"), c.Param("assetID"))
	answer(c, http.StatusOK, item, err)
}

func (h *contentHandlers) listTrash(c *gin.Context) {
	entries, err := h.service.ListTrash(c.Request.Context())
	answer(c, http.StatusOK, gin.H{"data": entries}, err)
}

// seenByCaller tells the answers who reads them: an admin can go on only with an
// upload of their own (005).
func seenByCaller() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(content.SeenBy(c.Request.Context(), c.GetString(ctxUserIDKey)))
		c.Next()
	}
}

func contentActor(c *gin.Context) content.Actor {
	return content.Actor{AccountID: c.GetString(ctxUserIDKey), CorrelationID: requestid.FromContext(c.Request.Context())}
}

// withVersion reads the version the admin's page was loaded with from If-Match
// (FR-010). A write without one is refused: it could silently overwrite.
func withVersion(next func(c *gin.Context, version int)) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.Trim(c.GetHeader("If-Match"), `"`)
		version, err := strconv.Atoi(header)
		if err != nil || version < 1 {
			code := "INVALID_VALUE"
			if header == "" {
				code = "REQUIRED"
			}
			writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
				Code: code, Location: problem.LocationHeader, Parameter: "If-Match",
			}))
			return
		}
		next(c, version)
	}
}

func answer(c *gin.Context, status int, value any, err error) {
	if err != nil {
		writeContentProblem(c, err)
		return
	}
	c.JSON(status, value)
}

func answerEmpty(c *gin.Context, err error) {
	if err != nil {
		writeContentProblem(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeContentProblem(c *gin.Context, err error) {
	var field *content.FieldError
	var inUse *content.InUseError
	switch {
	case errors.As(err, &field):
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: field.Code, Location: problem.LocationBody, Pointer: "#/" + field.Field,
		}))
	case errors.As(err, &inUse):
		writeProblem(c, problem.InUse(inUse.Count))
	case errors.Is(err, content.ErrNotFound):
		writeProblem(c, problem.NotFound())
	case errors.Is(err, content.ErrEditConflict):
		writeProblem(c, problem.EditConflict())
	case errors.Is(err, content.ErrNoPlayableMedia):
		writeProblem(c, problem.NoPlayableMedia())
	case errors.Is(err, content.ErrSeriesDeleted):
		writeProblem(c, problem.SeriesDeleted())
	case errors.Is(err, settings.ErrAdminLimit):
		writeProblem(c, problem.AdminLimit())
	case errors.Is(err, settings.ErrCannotRemoveSelf):
		writeProblem(c, problem.CannotRemoveSelf())
	case errors.Is(err, settings.ErrLastAdmin):
		writeProblem(c, problem.LastAdmin())
	case errors.Is(err, settings.ErrNotAdmin):
		writeProblem(c, problem.NotAuthorized())
	case errors.Is(err, content.ErrStateTransition):
		writeProblem(c, problem.UnsupportedStateTransition())
	case writeLiveProblem(c, err):
	case writeYouTubeProblem(c, err):
	default:
		writeProblem(c, problem.Internal(requestid.FromContext(c.Request.Context())))
	}
}
