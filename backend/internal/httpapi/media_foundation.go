package httpapi

import (
	"errors"
	"fmt"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// MediaFoundation is the media byte-pipeline boundary exposed to HTTP: upload
// intents, completions, status and admin retries.
type MediaFoundation struct {
	service   *media.Service
	publicURL func(key string) string
}

type MediaFoundationOptions struct {
	Service *media.Service
	// PublicURL returns the address a public key is served from, or "".
	PublicURL func(key string) string
}

func NewMediaFoundation(options MediaFoundationOptions) (*MediaFoundation, error) {
	if options.Service == nil {
		return nil, errors.New("media service is required")
	}
	publicURL := options.PublicURL
	if publicURL == nil {
		publicURL = func(string) string { return "" }
	}
	return &MediaFoundation{service: options.Service, publicURL: publicURL}, nil
}

// WithMediaFoundation mounts the media pipeline routes.
func WithMediaFoundation(foundation *MediaFoundation) RouterOption {
	return func(options *routerOptions) error {
		if foundation == nil || foundation.service == nil {
			return fmt.Errorf("complete media foundation is required")
		}
		if options.media != nil {
			return fmt.Errorf("media foundation is already configured")
		}
		options.media = foundation
		return nil
	}
}
