package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Owlah2025/gradex/backend/internal/catalog"
	"github.com/Owlah2025/gradex/backend/internal/problem"
)

type restoreBody struct {
	SourceRevisionID string `json:"source_revision_id"`
	Mode             string `json:"mode"`
}

func (h *authoringHandlers) restoreRequest(c *gin.Context, body restoreBody) (catalog.RestoreRevisionRequest, bool) {
	if _, err := uuid.Parse(body.SourceRevisionID); err != nil {
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "REQUIRED", Detail: "source_revision_id must name a revision", Location: problem.LocationBody, Parameter: "source_revision_id",
		}))
		return catalog.RestoreRevisionRequest{}, false
	}
	mode := body.Mode
	if mode == "" {
		// Full content is the default (D-119 item 11).
		mode = catalog.RestoreFullContent
	}
	return catalog.RestoreRevisionRequest{
		CourseID: c.Param("id"), SourceRevisionID: body.SourceRevisionID, Mode: mode,
		OwnerAccountID: c.GetString(ctxUserIDKey),
	}, true
}

func (h *authoringHandlers) writeRestoreError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, catalog.ErrRestoreModeInvalid):
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "RESTORE_MODE_INVALID", Detail: "mode must be FULL_CONTENT or STRUCTURE_ONLY", Location: problem.LocationBody, Parameter: "mode",
		}))
	case errors.Is(err, catalog.ErrRestoreSourceInvalid):
		writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
			Code: "RESTORE_SOURCE_INVALID", Detail: "Only a published revision of this course can be restored",
			Location: problem.LocationBody, Parameter: "source_revision_id",
		}))
	default:
		h.handleCatalogError(c, err)
	}
}

// listCourseHistory: GET /api/v1/courses/:id/history — the owner's version
// history, every revision Students were once served, newest first.
func (h *authoringHandlers) listCourseHistory(c *gin.Context) {
	history, err := h.repo.ListPublishedRevisions(c.Request.Context(), c.Param("id"), c.GetString(ctxUserIDKey))
	if err != nil {
		h.handleCatalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"revisions": history})
}

// previewRestore: POST /api/v1/courses/:id/history/restore-preview — what a
// restore would do, computed exactly as the restore computes it; writes
// nothing.
func (h *authoringHandlers) previewRestore(c *gin.Context) {
	var body restoreBody
	if !bindStrictJSON(c, &body, 1<<10) {
		return
	}
	req, ok := h.restoreRequest(c, body)
	if !ok {
		return
	}
	preview, err := h.repo.PreviewRestore(c.Request.Context(), req)
	if err != nil {
		h.writeRestoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

// restoreRevision: POST /api/v1/courses/:id/history/restore — rewrites the
// draft from a published revision (D-119 item 11). Nothing reaches Students
// until the draft is published.
func (h *authoringHandlers) restoreRevision(c *gin.Context) {
	var body restoreBody
	if !bindStrictJSON(c, &body, 1<<10) {
		return
	}
	req, ok := h.restoreRequest(c, body)
	if !ok {
		return
	}
	revision, err := h.repo.RestoreRevision(c.Request.Context(), req, req.OwnerAccountID)
	if err != nil {
		h.writeRestoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, revision)
}
