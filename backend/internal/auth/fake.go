package auth

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// FakeAuthenticator trusts a plain header instead of validating a real JWT.
// Dev/test only — deliberately not shaped like a JWT so nobody mistakes it
// for real auth. Swap for a real implementation of Authenticator later; every
// caller of this interface is unaffected.
type FakeAuthenticator struct{}

func NewFakeAuthenticator() *FakeAuthenticator { return &FakeAuthenticator{} }

func (f *FakeAuthenticator) UserFromRequest(c *gin.Context) (string, error) {
	userID := c.GetHeader("X-Debug-User-ID")
	if userID == "" {
		return "", fmt.Errorf("missing X-Debug-User-ID header (fake auth mode)")
	}
	now := time.Now().UTC()
	c.Set("authenticated_session", identity.Session{
		ID:                "fake-session-id",
		AccountID:         userID,
		State:             identity.SessionActive,
		AuthenticatedAt:   now,
		IdleExpiresAt:     now.Add(24 * time.Hour),
		AbsoluteExpiresAt: now.Add(24 * time.Hour),
	})
	return userID, nil
}
