package httpapi

import (
	"context"
	"errors"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
	"github.com/Owlah2025/alshimy/backend/internal/ratelimit"
)

var requiredSessionPolicyEndpoints = [...]string{
	"session-bootstrap",
	"sessions",
	"session-resolution",
	"session-renewals",
	"session-logout",
	"password-changes",
	"session-list",
	"session-end-all",
	"admin-ping",
	"session-confirmations",
}

type sessionCommands interface {
	Login(context.Context, identity.LoginRequest) (identity.SessionGrant, error)
	Resolve(context.Context, identity.SessionResolutionRequest) (identity.SessionView, error)
	Renew(context.Context, identity.SessionMutation) (identity.SessionGrant, error)
	Logout(context.Context, identity.SessionMutation) error
	ChangePassword(context.Context, identity.PasswordChangeCommand) (identity.SessionGrant, error)
	ListOwn(ctx context.Context, accountID string) ([]identity.OwnSession, error)
	LogoutAll(context.Context, identity.SessionMutation) error
	Confirm(context.Context, identity.SessionConfirmation) error
}

// SessionFoundation is the validated dependency set for the
// authenticated-session routes and their anonymous login bootstrap.
type SessionFoundation struct {
	security            *anonymousSecurity
	repository          sessionCommands
	authenticator       *auth.SessionAuthenticator
	compromised         identity.CompromisedRangeSource
	humanCheck          *HumanCheck
	limiter             *ratelimit.Limiter
	endpointPolicies    map[string]ratelimit.Policy
	loginRequestTimeout time.Duration
}

type SessionFoundationOptions struct {
	PublicOrigin        string
	CookieSigningKey    []byte
	AnonymousCSRFKey    []byte
	AnonymousSessionTTL time.Duration
	Repository          sessionCommands
	// Compromised screens every replacement password. It is required rather
	// than optional so a deployment cannot mount the password-change route with
	// screening quietly absent — the one route whose whole purpose is to
	// install a credential that will not be changed again.
	Compromised identity.CompromisedRangeSource
	// HumanCheck is required for the same reason: no deployment can answer
	// sign-in without it.
	HumanCheck          *HumanCheck
	Limiter             *ratelimit.Limiter
	EndpointPolicies    map[string]ratelimit.Policy
	LoginRequestTimeout time.Duration
}

func NewSessionFoundation(options SessionFoundationOptions) (*SessionFoundation, error) {
	security, err := newAnonymousSecurity(
		options.PublicOrigin,
		options.CookieSigningKey,
		options.AnonymousCSRFKey,
		options.AnonymousSessionTTL,
	)
	if err != nil {
		return nil, err
	}
	if options.Repository == nil || options.Limiter == nil {
		return nil, errors.New("session foundation dependencies are required")
	}
	if options.Compromised == nil {
		return nil, errors.New("session foundation compromised-password source is required")
	}
	if options.HumanCheck == nil {
		return nil, errors.New("session foundation human check is required")
	}
	if options.LoginRequestTimeout <= 0 {
		options.LoginRequestTimeout = time.Minute
	}
	endpointPolicies := make(map[string]ratelimit.Policy, len(options.EndpointPolicies))
	for endpoint, policy := range options.EndpointPolicies {
		if endpoint == "" || endpoint != policy.Endpoint {
			return nil, errors.New("session endpoint policy key does not match its endpoint")
		}
		if err := policy.Validate(); err != nil {
			return nil, err
		}
		endpointPolicies[endpoint] = policy
	}
	for _, endpoint := range requiredSessionPolicyEndpoints {
		if _, configured := endpointPolicies[endpoint]; !configured {
			return nil, errors.New("required session endpoint policy is missing")
		}
	}
	authenticator, err := auth.NewSessionAuthenticator(options.Repository)
	if err != nil {
		return nil, err
	}
	return &SessionFoundation{
		security:            security,
		repository:          options.Repository,
		authenticator:       authenticator,
		compromised:         options.Compromised,
		humanCheck:          options.HumanCheck,
		limiter:             options.Limiter,
		endpointPolicies:    endpointPolicies,
		loginRequestTimeout: options.LoginRequestTimeout,
	}, nil
}
