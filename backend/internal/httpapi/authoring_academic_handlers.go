package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Owlah2025/gradex/backend/internal/academic"
	"github.com/Owlah2025/gradex/backend/internal/problem"
)

// Instructor academic reads for Subject-first authoring (D-091 §9, T4-B).
//
// These are the entire academic authority an Instructor holds. They are behind
// CapContentManagement, never CapAcademicCatalog, so an Instructor can find a
// canonical Subject and can never create, amend, retire, or map one. That is the
// same shape T3 used to give Students an option projection over the same catalog
// without granting them Admin capability.
//
// Everything here is read-only by construction: the group mounts no mutation
// route at all, so there is no handler to reach even with a forged method.
type authoringAcademicHandlers struct{ repo *academic.Repository }

// listInstitutions returns the universities an Instructor may author against.
//
// Retired institutions are excluded by the projection. Nothing is hardcoded:
// Kuwait University is the only launch Institution, but it is data, and a second
// institution appears here the moment the catalog holds one.
func (h *authoringAcademicHandlers) listInstitutions(c *gin.Context) {
	options, err := h.repo.ListInstitutionOptions(c.Request.Context())
	if err != nil {
		writeAcademicError(c, err)
		return
	}
	c.JSON(http.StatusOK, options)
}

// searchSubjects finds active canonical Subjects within one Institution by
// official code, normalized code, or either title.
func (h *authoringAcademicHandlers) searchSubjects(c *gin.Context) {
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	options, err := h.repo.SearchAuthoringSubjects(c.Request.Context(), academic.SearchAuthoringSubjectsRequest{
		InstitutionID: c.Param("institutionId"),
		Query:         c.Query("q"),
		Limit:         limit,
	})
	if err != nil {
		writeAcademicError(c, err)
		return
	}
	c.JSON(http.StatusOK, options)
}

// getSubject resolves one Subject in the same shape as the search, so an
// authoring surface can render a Course's stored Subject — including a retired
// historical one on a published Course — without the Instructor searching again.
func (h *authoringAcademicHandlers) getSubject(c *gin.Context) {
	option, err := h.repo.GetAuthoringSubject(c.Request.Context(),
		c.Param("institutionId"), c.Param("subjectId"))
	if err != nil {
		writeAcademicError(c, err)
		return
	}
	c.JSON(http.StatusOK, option)
}

// Instructor academic self-service (D-119): add a missing university or
// subject and use it at once. Admins review the creation afterwards.

type instructorInstitutionBody struct {
	NameAr             string `json:"name_ar"`
	NameEn             string `json:"name_en"`
	CountryCode        string `json:"country_code"`
	MaxAcademicLevel   int    `json:"max_academic_level"`
	HasFoundationStage bool   `json:"has_foundation_stage"`
}

type instructorSubjectBody struct {
	TitleAr      string  `json:"title_ar"`
	TitleEn      string  `json:"title_en"`
	OfficialCode *string `json:"official_code"`
}

func writeInstructorAcademicError(c *gin.Context, err error) {
	var duplicate *academic.DuplicateInstitutionError
	if errors.As(err, &duplicate) && duplicate.Existing != nil {
		c.Header("Content-Type", "application/problem+json")
		c.JSON(http.StatusConflict, gin.H{
			"type":                 "https://api.gradex.com/problems/state-conflict",
			"title":                "State conflict",
			"status":               http.StatusConflict,
			"code":                 "INSTITUTION_ALREADY_EXISTS",
			"existing_institution": duplicate.Existing,
		})
		return
	}
	if errors.Is(err, academic.ErrInstructorIneligible) {
		writeProblem(c, problem.NotAuthorized())
		return
	}
	if errors.Is(err, academic.ErrRetired) {
		writeProblem(c, problem.StateConflict())
		return
	}
	writeAcademicError(c, err)
}

// createInstitution: POST /api/v1/authoring/academic/institutions
func (h *authoringAcademicHandlers) createInstitution(c *gin.Context) {
	var body instructorInstitutionBody
	if !bindStrictJSON(c, &body, 1<<12) {
		return
	}
	created, err := h.repo.InstructorCreateInstitution(c.Request.Context(), academic.InstructorCreateInstitutionRequest{
		InstructorAccountID: c.GetString(ctxUserIDKey),
		NameAr:              body.NameAr, NameEn: body.NameEn, CountryCode: body.CountryCode,
		MaxAcademicLevel: body.MaxAcademicLevel, HasFoundationStage: body.HasFoundationStage,
	})
	if err != nil {
		writeInstructorAcademicError(c, err)
		return
	}
	c.JSON(http.StatusCreated, created)
}

// createSubject: POST /api/v1/authoring/academic/institutions/:institutionId/subjects
func (h *authoringAcademicHandlers) createSubject(c *gin.Context) {
	if _, err := uuid.Parse(c.Param("institutionId")); err != nil {
		writeProblem(c, problem.NotFound())
		return
	}
	var body instructorSubjectBody
	if !bindStrictJSON(c, &body, 1<<12) {
		return
	}
	created, err := h.repo.InstructorCreateSubject(c.Request.Context(), academic.InstructorCreateSubjectRequest{
		InstructorAccountID: c.GetString(ctxUserIDKey), InstitutionID: c.Param("institutionId"),
		TitleAr: body.TitleAr, TitleEn: body.TitleEn, OfficialCode: body.OfficialCode,
	})
	if err != nil {
		writeInstructorAcademicError(c, err)
		return
	}
	c.JSON(http.StatusCreated, created)
}
