package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Owlah2025/gradex/backend/internal/catalog"
	"github.com/Owlah2025/gradex/backend/internal/problem"
)

// instructorPriceBody is the Course owner's price change (D-119). It carries a
// price and an optional reason; offer prices stay an Admin promotion and are
// not accepted here, so a strict decode refuses them as unknown fields.
type instructorPriceBody struct {
	PriceMinorUnits *int64 `json:"price_minor_units"`
	Reason          string `json:"reason"`
}

const instructorPriceReasonMax = 500

func parseInstructorPriceBody(c *gin.Context) (*instructorPriceBody, bool) {
	var body instructorPriceBody
	if !bindStrictJSON(c, &body, 1<<12) {
		return nil, false
	}
	if body.PriceMinorUnits == nil || *body.PriceMinorUnits < 0 {
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "INVALID_PRICE", Detail: "Price must be non-negative integer minor units",
			Location: problem.LocationBody, Parameter: "price_minor_units",
		}))
		return nil, false
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if len([]rune(body.Reason)) > instructorPriceReasonMax {
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "REASON_TOO_LONG", Detail: "Reason must be at most 500 characters",
			Location: problem.LocationBody, Parameter: "reason",
		}))
		return nil, false
	}
	return &body, true
}

// handleInstructorPricingError maps pricing refusals first, then everything
// the authoring surface already names (ownership, owner eligibility, Admin
// lifecycle).
func (h *authoringHandlers) handleInstructorPricingError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, catalog.ErrInvalidPrice):
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "INVALID_PRICE", Detail: "Price must be non-negative integer minor units",
			Location: problem.LocationBody, Parameter: "price_minor_units",
		}))
	case errors.Is(err, catalog.ErrInvalidOfferPrice):
		// The Course has an Admin offer that the new regular price would not
		// stay above.
		writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
			Code: "PRICE_BELOW_ACTIVE_OFFER", Detail: "The price must stay above the Course's active offer price",
			Location: problem.LocationBody, Parameter: "price_minor_units",
		}))
	case errors.Is(err, catalog.ErrOfferPriceAdminOwned):
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "OFFER_PRICE_ADMIN_OWNED", Detail: "Offer prices are set by administrators",
			Location: problem.LocationBody,
		}))
	default:
		h.handleCatalogError(c, err)
	}
}

// setCoursePrice: PUT /api/v1/courses/:id/price — the owner's full-Course
// price, live immediately. Pending purchase requests keep their snapshots.
func (h *authoringHandlers) setCoursePrice(c *gin.Context) {
	body, ok := parseInstructorPriceBody(c)
	if !ok {
		return
	}
	accountID := c.GetString(ctxUserIDKey)
	change, err := h.repo.SetCoursePrice(c.Request.Context(), catalog.SetCoursePriceRequest{
		CourseID: c.Param("id"), InstructorAccountID: accountID, ActorDescriptor: accountID,
		PriceMinorUnits: *body.PriceMinorUnits, Reason: body.Reason,
	})
	if err != nil {
		h.handleInstructorPricingError(c, err)
		return
	}
	c.JSON(http.StatusOK, change)
}

// setSectionPrice: PUT /api/v1/courses/:id/sections/:sectionId/price — the
// owner's price for one stable Section identity.
func (h *authoringHandlers) setSectionPrice(c *gin.Context) {
	if _, err := uuid.Parse(c.Param("sectionId")); err != nil {
		writeProblem(c, problem.NotFound())
		return
	}
	body, ok := parseInstructorPriceBody(c)
	if !ok {
		return
	}
	accountID := c.GetString(ctxUserIDKey)
	change, err := h.repo.SetSectionPrice(c.Request.Context(), catalog.SetSectionPriceRequest{
		CourseID: c.Param("id"), SectionIdentityID: c.Param("sectionId"),
		InstructorAccountID: accountID, ActorDescriptor: accountID,
		PriceMinorUnits: *body.PriceMinorUnits, Reason: body.Reason,
	})
	if err != nil {
		h.handleInstructorPricingError(c, err)
		return
	}
	c.JSON(http.StatusOK, change)
}

// ownerPriceChange is the owner's view of one price change. Who changed it is
// reduced to "you" or "GradeX"; an Admin's account and stated reason are
// internal and never reach the Instructor.
type ownerPriceChange struct {
	ID                      string    `json:"id"`
	SectionID               *string   `json:"section_id,omitempty"`
	OldValueMinorUnits      *int64    `json:"old_value_minor_units"`
	NewValueMinorUnits      int64     `json:"new_value_minor_units"`
	OldOfferPriceMinorUnits *int64    `json:"old_offer_price_minor_units"`
	OfferPriceMinorUnits    *int64    `json:"offer_price_minor_units"`
	ChangedBy               string    `json:"changed_by"`
	Reason                  string    `json:"reason,omitempty"`
	ChangedAt               time.Time `json:"changed_at"`
}

// getPriceHistory: GET /api/v1/courses/:id/price-history — the owner's view of
// the append-only price history.
func (h *authoringHandlers) getPriceHistory(c *gin.Context) {
	history, err := h.repo.GetCoursePriceHistory(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleInstructorPricingError(c, err)
		return
	}
	accountID := c.GetString(ctxUserIDKey)
	projected := make([]ownerPriceChange, 0, len(history))
	for _, change := range history {
		row := ownerPriceChange{
			ID: change.ID, SectionID: change.SectionID,
			OldValueMinorUnits: change.OldValueMinorUnits, NewValueMinorUnits: change.NewValueMinorUnits,
			OldOfferPriceMinorUnits: change.OldOfferPriceMinorUnits, OfferPriceMinorUnits: change.OfferPriceMinorUnits,
			ChangedBy: "GRADEX", ChangedAt: change.ChangedAt,
		}
		if change.ChangedByAccountID == accountID {
			row.ChangedBy, row.Reason = "YOU", change.Reason
		}
		projected = append(projected, row)
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, projected)
}

type sectionListingBody struct {
	ListedForSale *bool `json:"listed_for_sale"`
}

// setSectionListing: PUT /api/v1/courses/:id/sections/:sectionId/listing —
// the owner lists or withdraws one Section for sale on its own (D-119 item 3).
// A pending request keeps its quote; withdrawing only stops new requests.
func (h *authoringHandlers) setSectionListing(c *gin.Context) {
	if _, err := uuid.Parse(c.Param("sectionId")); err != nil {
		writeProblem(c, problem.NotFound())
		return
	}
	var body sectionListingBody
	if !bindStrictJSON(c, &body, 1<<10) {
		return
	}
	if body.ListedForSale == nil {
		writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
			Code: "LISTED_FOR_SALE_REQUIRED", Detail: "listed_for_sale must be true or false",
			Location: problem.LocationBody, Parameter: "listed_for_sale",
		}))
		return
	}
	listing, err := h.repo.SetSectionListing(c.Request.Context(), catalog.SetSectionListingRequest{
		CourseID: c.Param("id"), SectionIdentityID: c.Param("sectionId"),
		InstructorAccountID: c.GetString(ctxUserIDKey), Listed: *body.ListedForSale,
	})
	if err != nil {
		if errors.Is(err, catalog.ErrSectionPriceRequired) {
			writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
				Code: "SECTION_PRICE_REQUIRED", Detail: "Set a price for this section before listing it for sale",
				Location: problem.LocationPath, Parameter: "sectionId",
			}))
			return
		}
		h.handleInstructorPricingError(c, err)
		return
	}
	c.JSON(http.StatusOK, listing)
}

type lessonReleaseBody struct {
	ReleaseState string `json:"release_state"`
}

// setLessonRelease: PUT /api/v1/courses/:id/lessons/:lessonId/release — the
// owner marks a Lesson Coming soon, releases it, locks it or unlocks it
// (D-119 item 6). The change is immediate for every Student; ownership and
// Progress are untouched.
func (h *authoringHandlers) setLessonRelease(c *gin.Context) {
	if _, err := uuid.Parse(c.Param("lessonId")); err != nil {
		writeProblem(c, problem.NotFound())
		return
	}
	var body lessonReleaseBody
	if !bindStrictJSON(c, &body, 1<<10) {
		return
	}
	release, err := h.repo.SetLessonRelease(c.Request.Context(), catalog.SetLessonReleaseRequest{
		CourseID: c.Param("id"), LessonIdentityID: c.Param("lessonId"),
		InstructorAccountID: c.GetString(ctxUserIDKey), State: body.ReleaseState,
	})
	if err != nil {
		switch {
		case errors.Is(err, catalog.ErrLessonReleaseStateInvalid):
			writeProblem(c, problem.ValidationFailed().WithViolations(problem.Violation{
				Code: "LESSON_RELEASE_STATE_INVALID", Detail: "release_state must be RELEASED, UNRELEASED or LOCKED",
				Location: problem.LocationBody, Parameter: "release_state",
			}))
		case errors.Is(err, catalog.ErrLessonAlreadyServed):
			writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
				Code: "LESSON_ALREADY_RELEASED", Detail: "A lesson Students have already been served can be locked, not marked coming soon",
				Location: problem.LocationBody, Parameter: "release_state",
			}))
		case errors.Is(err, catalog.ErrLessonNotReleased):
			writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
				Code: "LESSON_NOT_RELEASED", Detail: "A coming-soon lesson is released, not locked",
				Location: problem.LocationBody, Parameter: "release_state",
			}))
		case errors.Is(err, catalog.ErrLessonNotLive):
			writeProblem(c, problem.StateConflict().WithViolations(problem.Violation{
				Code: "LESSON_NOT_LIVE", Detail: "Only a lesson students were served can be locked",
				Location: problem.LocationPath, Parameter: "lessonId",
			}))
		default:
			h.handleInstructorPricingError(c, err)
		}
		return
	}
	c.JSON(http.StatusOK, release)
}
