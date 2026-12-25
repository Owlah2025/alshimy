package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
)

// settingsRequestBodyLimit fits the longest about text (20,000 characters of
// four bytes) with the other fields.
const settingsRequestBodyLimit int64 = 128 * 1024

// SettingsFoundation is the site settings and the admins list exposed to HTTP
// (spec 002, US5).
type SettingsFoundation struct {
	service      *settings.Service
	contactEmail *string
}

// NewSettingsFoundation takes the address that answers to the site's mails also
// go to (EMAIL_REPLY_TO). Without one the site names no address.
func NewSettingsFoundation(service *settings.Service, contactEmail string) (*SettingsFoundation, error) {
	if service == nil {
		return nil, errors.New("settings service is required")
	}
	foundation := &SettingsFoundation{service: service}
	if contactEmail != "" {
		foundation.contactEmail = &contactEmail
	}
	return foundation, nil
}

// publicSettings is what the admins wrote, and the address of the environment.
type publicSettings struct {
	settings.Public
	ContactEmail *string `json:"contact_email"`
}

// WithSettingsFoundation mounts the public settings and their admin routes.
func WithSettingsFoundation(foundation *SettingsFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil || foundation.service == nil {
			return fmt.Errorf("complete settings foundation is required")
		}
		if options.settings != nil {
			return fmt.Errorf("settings foundation is already configured")
		}
		options.settings = foundation
		return nil
	}
}

// mountPublicSettingsRoute serves what the header, menu and footer show to
// anyone. It answers the public fields alone (contracts/http-api.md).
func mountPublicSettingsRoute(v1 *gin.RouterGroup, foundation *SettingsFoundation) {
	v1.GET("/site-settings", func(c *gin.Context) {
		value, err := foundation.service.Get(c.Request.Context())
		if err == nil {
			c.Header("Cache-Control", "public, max-age=60")
		}
		answer(c, http.StatusOK, publicSettings{value.Public, foundation.contactEmail}, err)
	})
}

type addAdminBody struct {
	Email string `json:"email" binding:"required,max=320"`
}

// intakeBody has to say whether the intake is open: a word that is missing must
// not close it.
type intakeBody struct {
	Open    *bool  `json:"open" binding:"required"`
	Message string `json:"message"`
}

func mountSettingsRoutes(admin *gin.RouterGroup, foundation *SettingsFoundation, boundary adminBoundary) {
	service := foundation.service

	site := boundary.group(admin, "/site-settings", identity.CapAdminOperations)
	site.GET("", func(c *gin.Context) {
		value, err := service.Get(c.Request.Context())
		answer(c, http.StatusOK, value, err)
	})
	site.PUT("", strictJSONMiddleware(func() any { return new(settings.Input) }, settingsRequestBodyLimit),
		withVersion(func(c *gin.Context, version int) {
			value, err := service.Update(c.Request.Context(), contentActor(c), version, *bound[settings.Input](c))
			answer(c, http.StatusOK, value, err)
		}))

	// The switch stands in the inbox, so whoever answers questions may press it.
	boundary.group(admin, "/question-intake", identity.CapContentManagement).PUT("", body[intakeBody](), func(c *gin.Context) {
		request := bound[intakeBody](c)
		intake, err := service.SetIntake(c.Request.Context(), contentActor(c), settings.Intake{Open: *request.Open, Message: request.Message})
		answer(c, http.StatusOK, intake, err)
	})

	admins := boundary.group(admin, "/admins", identity.CapAdminOperations)
	admins.GET("", func(c *gin.Context) {
		list, err := service.ListAdmins(c.Request.Context(), contentActor(c))
		answer(c, http.StatusOK, gin.H{"data": list, "limit": settings.MaxAdmins}, err)
	})
	admins.POST("", body[addAdminBody](), func(c *gin.Context) {
		added, err := service.AddAdmin(c.Request.Context(), contentActor(c), bound[addAdminBody](c).Email)
		answer(c, http.StatusCreated, added, err)
	})
	admins.DELETE("/:email", func(c *gin.Context) {
		answerEmpty(c, service.RemoveAdmin(c.Request.Context(), contentActor(c), c.Param("email")))
	})
}
