package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Owlah2025/gradex/backend/internal/catalog"
	"github.com/Owlah2025/gradex/backend/internal/problem"
)

type copyLessonBody struct {
	TargetCourseID  string `json:"target_course_id"`
	TargetSectionID string `json:"target_section_id"`
	Mode            string `json:"mode"`
}

// copyLesson: POST /api/v1/courses/:id/lessons/:lessonId/copy — copies one
// Lesson into a Section of another Course the owner holds (D-119 item 10).
func (h *authoringHandlers) copyLesson(c *gin.Context) {
	if _, err := uuid.Parse(c.Param("lessonId")); err != nil {
		writeProblem(c, problem.NotFound())
		return
	}
	var body copyLessonBody
	if !bindStrictJSON(c, &body, 1<<12) {
		return
	}
	for parameter, value := range map[string]string{"target_course_id": body.TargetCourseID, "target_section_id": body.TargetSectionID} {
		if _, err := uuid.Parse(value); err != nil {
			writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
				Code: "REQUIRED", Detail: parameter + " must name a course or section", Location: problem.LocationBody, Parameter: parameter,
			}))
			return
		}
	}
	accountID := c.GetString(ctxUserIDKey)
	copied, err := h.repo.CopyLesson(c.Request.Context(), catalog.CopyLessonRequest{
		SourceCourseID: c.Param("id"), LessonIdentityID: c.Param("lessonId"),
		TargetCourseID: body.TargetCourseID, TargetSectionID: body.TargetSectionID,
		Mode: body.Mode, OwnerAccountID: accountID,
	}, accountID)
	if err != nil {
		switch {
		case errors.Is(err, catalog.ErrCopyModeInvalid):
			writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
				Code: "COPY_MODE_INVALID", Detail: "mode must be STRUCTURE_ONLY or FULL_LESSON", Location: problem.LocationBody, Parameter: "mode",
			}))
		case errors.Is(err, catalog.ErrCopySameCourse):
			writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
				Code: "COPY_SAME_COURSE", Detail: "A lesson is copied to another course; within a course it is moved",
				Location: problem.LocationBody, Parameter: "target_course_id",
			}))
		default:
			h.handleCatalogError(c, err)
		}
		return
	}
	c.JSON(http.StatusCreated, copied)
}

// listCopyTargets: GET /api/v1/courses/:id/copy-targets — the owner's other
// Courses and their Sections a Lesson of this Course may be copied to.
func (h *authoringHandlers) listCopyTargets(c *gin.Context) {
	targets, err := h.repo.ListCopyTargets(c.Request.Context(), c.Param("id"), c.GetString(ctxUserIDKey))
	if err != nil {
		h.handleCatalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"targets": targets})
}
