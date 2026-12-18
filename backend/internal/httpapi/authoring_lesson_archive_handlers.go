package httpapi

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Owlah2025/gradex/backend/internal/catalog"
	"github.com/Owlah2025/gradex/backend/internal/problem"
)

// archiveLesson: POST /api/v1/courses/:id/lessons/:lessonId/archive — the
// owner archives a published Lesson at once. Students whose access predates
// the archive keep it; nobody gains it afterwards. Permanent and idempotent.
func (h *authoringHandlers) archiveLesson(c *gin.Context) {
	if _, err := uuid.Parse(c.Param("lessonId")); err != nil {
		writeProblem(c, problem.NotFound())
		return
	}
	archive, err := h.repo.ArchiveLesson(c.Request.Context(), catalog.ArchiveLessonRequest{
		CourseID: c.Param("id"), LessonIdentityID: c.Param("lessonId"),
		InstructorAccountID: c.GetString(ctxUserIDKey),
	})
	if err != nil {
		switch {
		case errors.Is(err, catalog.ErrLessonNotInLiveCourse):
			writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
				Code: "LESSON_NOT_LIVE", Detail: "Only a lesson in the published course can be archived",
				Location: problem.LocationPath, Parameter: "lessonId",
			}))
		case errors.Is(err, catalog.ErrLastCurriculumLesson):
			writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
				Code: "LAST_LESSON", Detail: "The last lesson of the published course cannot be archived",
				Location: problem.LocationPath, Parameter: "lessonId",
			}))
		case errors.Is(err, catalog.ErrLastListedSectionLesson):
			writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
				Code: "LAST_LISTED_SECTION_LESSON", Detail: "Withdraw the section from sale before archiving its last open lesson",
				Location: problem.LocationPath, Parameter: "lessonId",
			}))
		default:
			h.handleInstructorPricingError(c, err)
		}
		return
	}
	c.JSON(http.StatusOK, archive)
}

type renameLessonFileBody struct {
	FileID        string `json:"file_id"`
	DisplayNameAr string `json:"display_name_ar"`
	DisplayNameEn string `json:"display_name_en"`
}

// renameLessonFile: PATCH /api/v1/courses/:id/revisions/:revisionId/lessons/:lessonId/files
// — renames one candidate file in place, with no new upload.
func (h *authoringHandlers) renameLessonFile(c *gin.Context) {
	accountID := c.GetString(ctxUserIDKey)
	var body renameLessonFileBody
	if !bindStrictJSON(c, &body, 1<<12) {
		return
	}
	if body.FileID == "" {
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "REQUIRED", Detail: "file_id is required", Location: problem.LocationBody, Parameter: "file_id",
		}))
		return
	}
	if _, err := uuid.Parse(body.FileID); err != nil {
		writeProblem(c, problem.NotFound())
		return
	}
	file, err := h.repo.RenameLessonFile(c.Request.Context(), catalog.RenameLessonFileRequest{
		CourseID: c.Param("id"), RevisionID: c.Param("revisionId"), LessonID: c.Param("lessonId"),
		FileID: body.FileID, OwnerAccountID: accountID,
		DisplayNameAr: body.DisplayNameAr, DisplayNameEn: body.DisplayNameEn,
	}, accountID)
	if errors.Is(err, catalog.ErrLessonFileNameInvalid) {
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "LESSON_FILE_NAME_INVALID", Detail: "Both display names are required, up to 200 characters",
			Location: problem.LocationBody, Parameter: "display_name_ar",
		}))
		return
	}
	if err != nil {
		h.handleCatalogError(c, err)
		return
	}
	c.JSON(http.StatusOK, file)
}
