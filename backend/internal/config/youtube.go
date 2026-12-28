package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// GoogleYouTubeAPIBaseURL is the address of the YouTube Data API, and the only
// one a deployment outside development may use. The tests point it at a fake.
const GoogleYouTubeAPIBaseURL = "https://www.googleapis.com/youtube/v3"

const (
	defaultLiveCheckInterval = 90 * time.Second
	minLiveCheckInterval     = time.Minute
	maxLiveCheckInterval     = 2 * time.Minute

	defaultSyncInterval = 30 * time.Minute
	minSyncInterval     = 10 * time.Minute
	maxSyncInterval     = time.Hour
)

// YouTubeSettings is what the API and the worker need to read YouTube
// (spec 004, contracts/youtube.md). Without a key the site runs and the screens
// say that YouTube is not connected.
type YouTubeSettings struct {
	apiKey            Secret
	apiBaseURL        string
	liveCheckInterval time.Duration
	syncInterval      time.Duration
}

func (s YouTubeSettings) Connected() bool                  { return !s.apiKey.IsEmpty() }
func (s YouTubeSettings) APIKey() Secret                   { return s.apiKey }
func (s YouTubeSettings) APIBaseURL() string               { return s.apiBaseURL }
func (s YouTubeSettings) LiveCheckInterval() time.Duration { return s.liveCheckInterval }
func (s YouTubeSettings) SyncInterval() time.Duration      { return s.syncInterval }

func (s YouTubeSettings) validate(environment Environment, p *parser) {
	if err := validateProviderAddress(s.apiBaseURL, GoogleYouTubeAPIBaseURL, "YouTube's", environment); err != nil {
		p.errf("YOUTUBE_API_BASE_URL %v", err)
	}
	for _, interval := range []struct {
		name            string
		value, min, max time.Duration
	}{
		{"LIVE_CHECK_INTERVAL", s.liveCheckInterval, minLiveCheckInterval, maxLiveCheckInterval},
		{"SYNC_INTERVAL", s.syncInterval, minSyncInterval, maxSyncInterval},
	} {
		switch {
		case interval.value <= 0:
			p.errf("%s must be positive, got %s", interval.name, interval.value)
		case interval.value > interval.max:
			p.errf("%s must be at most %s, got %s", interval.name, interval.max, interval.value)
		case interval.value < interval.min && environment != EnvDevelopment:
			p.errf("%s must be at least %s outside development, got %s", interval.name, interval.min, interval.value)
		}
	}
}

// validateProviderAddress accepts a provider's own address, and in development
// that of a fake one.
func validateProviderAddress(raw, own, whose string, environment Environment) error {
	if raw == own {
		return nil
	}
	if environment != EnvDevelopment {
		return fmt.Errorf("must be %s own address outside development", whose)
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("must be an absolute http(s) URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || strings.HasSuffix(raw, "/") {
		return errors.New("must not contain credentials, a query, a fragment or a slash at the end")
	}
	return nil
}
