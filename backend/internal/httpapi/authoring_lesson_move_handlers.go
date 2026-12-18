package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Owlah2025/gradex/backend/internal/catalog"
	"github.com/Owlah2025/gradex/backend/internal/problem"
)

type moveLessonBody struct {
	SectionID string `json:"section_id"`
}

// moveLesson: POST /api/v1/courses/:id/revisions/:revisionId/lessons/:lessonId/move
// — places a candidate Lesson in another Section of the same candidate
// (D-119 item 9). A Section of another Course is not found.
func (h *authoringHandlers) moveLesson(c *gin.Context) {
	accountID := c.GetString(ctxUserIDKey)
	var body moveLessonBody
	if !bindStrictJSON(c, &body, 1<<12) {
		return
	}
	if body.SectionID == "" {
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "REQUIRED", Detail: "section_id is required",
			Location: problem.LocationBody, Parameter: "section_id",
		}))
		return
	}
	if _, err := uuid.Parse(body.SectionID); err != nil {
		writeProblem(c, problem.NotFound())
		return
	}
	revision, err := h.repo.MoveLesson(c.Request.Context(), catalog.MoveLessonRequest{
		CourseID: c.Param("id"), RevisionID: c.Param("revisionId"), LessonID: c.Param("lessonId"),
		DestinationSectionID: body.SectionID, OwnerAccountID: accountID,
	}, accountID)
	if errors.Is(err, catalog.ErrLessonMoveSameSection) {
		writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
			Code: "LESSON_ALREADY_IN_SECTION", Detail: "The lesson is already in that section",
			Location: problem.LocationBody, Parameter: "section_id",
		}))
		return
	}
	if err != nil {
		h.handleCatalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, revision)
}

type moveImpactResponse struct {
	Moves []catalog.LessonMoveImpact `json:"moves"`
}

// moveImpact: GET /api/v1/courses/:id/revisions/:revisionId/move-impact — what
// publishing the candidate's moves would do: which Lessons change Section and
// how many Students keep each one. Counts only.
func (h *authoringHandlers) moveImpact(c *gin.Context) {
	accountID := c.GetString(ctxUserIDKey)
	moves, err := h.repo.CandidateMoveImpacts(c.Request.Context(), c.Param("id"), c.Param("revisionId"), accountID)
	if err != nil {
		h.handleCatalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, moveImpactResponse{Moves: moves})
}
