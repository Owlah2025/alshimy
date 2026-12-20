package httpapi

import (
	"errors"
	"fmt"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// MediaFoundation is the media byte-pipeline boundary exposed to HTTP: upload
// intents, completions, status and admin retries. Delivery to students is
// rebuilt with series in spec 002.
type MediaFoundation struct {
	service *media.Service
}

type MediaFoundationOptions struct {
	Service *media.Service
}

func NewMediaFoundation(options MediaFoundationOptions) (*MediaFoundation, error) {
	if options.Service == nil {
		return nil, errors.New("media service is required")
	}
	return &MediaFoundation{service: options.Service}, nil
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
