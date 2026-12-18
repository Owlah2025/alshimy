package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	adminread "github.com/Owlah2025/gradex/backend/internal/admin"
	"github.com/Owlah2025/gradex/backend/internal/problem"
	"github.com/Owlah2025/gradex/backend/internal/requestid"
)

const activityReviewBodyLimit int64 = 8 * 1024

type activityReviewBody struct {
	State            string `json:"state"`
	ExpectedRevision *int64 `json:"expected_revision"`
}

type activityReviewNoteBody struct {
	Body string `json:"body"`
}

type adminActivityReviewHandlers struct {
	service AdminActivityReviewService
}

func writeActivityReviewError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, adminread.ErrActivityEventNotFound):
		writeProblem(c, problem.NotFound())
	case errors.Is(err, adminread.ErrActivityReviewConflict):
		writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
			Code: "REVIEW_CHANGED", Location: problem.LocationBody, Parameter: "expected_revision",
			Detail: "another administrator changed this review; reload it before changing it again",
		}))
	case errors.Is(err, adminread.ErrInvalidInput):
		writeProblem(c, problem.ValidationFailed())
	case errors.Is(err, adminread.ErrUnauthorized):
		writeProblem(c, problem.NotAuthorized())
	default:
		writeProblem(c, problem.Internal(requestid.FromContext(c.Request.Context())))
	}
}

// setReview: PUT /api/v1/admin/audit-events/:eventId/review
func (h *adminActivityReviewHandlers) setReview(c *gin.Context) {
	principal, ok := principalFrom(c)
	if !ok {
		writeProblem(c, problem.NotAuthorized())
		return
	}
	var body activityReviewBody
	if !bindStrictJSON(c, &body, activityReviewBodyLimit) {
		return
	}
	review, err := h.service.SetActivityReview(c.Request.Context(), adminread.SetActivityReviewRequest{
		Principal: principal, AuditEventID: c.Param("eventId"),
		State: body.State, ExpectedRevision: body.ExpectedRevision,
	})
	if err != nil {
		writeActivityReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, review)
}

// addNote: POST /api/v1/admin/audit-events/:eventId/notes
func (h *adminActivityReviewHandlers) addNote(c *gin.Context) {
	principal, ok := principalFrom(c)
	if !ok {
		writeProblem(c, problem.NotAuthorized())
		return
	}
	var body activityReviewNoteBody
	if !bindStrictJSON(c, &body, activityReviewBodyLimit) {
		return
	}
	note, err := h.service.AddActivityReviewNote(c.Request.Context(), adminread.AddActivityReviewNoteRequest{
		Principal: principal, AuditEventID: c.Param("eventId"), Body: body.Body,
	})
	if err != nil {
		writeActivityReviewError(c, err)
		return
	}
	c.JSON(http.StatusCreated, note)
}

// listNotes: GET /api/v1/admin/audit-events/:eventId/notes
func (h *adminActivityReviewHandlers) listNotes(c *gin.Context) {
	principal, ok := principalFrom(c)
	if !ok {
		writeProblem(c, problem.NotAuthorized())
		return
	}
	notes, err := h.service.ListActivityReviewNotes(c.Request.Context(), adminread.ActivityReviewNotesRequest{
		Principal: principal, AuditEventID: c.Param("eventId"),
	})
	if err != nil {
		writeActivityReviewError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"notes": notes})
}
