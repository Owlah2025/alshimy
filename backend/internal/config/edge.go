package config

import (
	"net/url"
	"regexp"
)

// The two things the site asks of Cloudflare (spec 009): whether the visitor of
// a sign-in form is a person (Turnstile), and to forget its copies of a file
// that was deleted.

// HumanCheckMode says who answers for a visitor's human check.
type HumanCheckMode string

const (
	// HumanCheckFixture accepts Cloudflare's published dummy token and nothing
	// else. It is for development and CI, and is refused everywhere else.
	HumanCheckFixture   HumanCheckMode = "fixture"
	HumanCheckTurnstile HumanCheckMode = "turnstile"
)

// TurnstileTestSiteKey is the published site key that always passes and makes
// the browser send the dummy token
// (https://developers.cloudflare.com/turnstile/troubleshooting/testing/).
const TurnstileTestSiteKey = "1x00000000000000000000AA"

// turnstileTestKey matches every published test key, of a site and secret. A
// real key starts with 0x.
var turnstileTestKey = regexp.MustCompile(`^[1-3]x0+[A-F]{2}$`)

// HumanCheckSettings is what the API needs to have a check verified.
type HumanCheckSettings struct {
	mode      HumanCheckMode
	siteKey   string
	secretKey Secret
}

func (s HumanCheckSettings) Mode() HumanCheckMode { return s.mode }

// SiteKey is public: every form shows it to Cloudflare's script.
func (s HumanCheckSettings) SiteKey() string   { return s.siteKey }
func (s HumanCheckSettings) SecretKey() Secret { return s.secretKey }

// UsesTestKeys reports that the secret is a published test key. Cloudflare's
// answers for one name example.com and no action, so there is nothing to
// compare. Production refuses these keys.
func (s HumanCheckSettings) UsesTestKeys() bool {
	return s.secretKey.matches(turnstileTestKey)
}

func humanCheckSettings(p *parser, environment Environment, secretKey Secret) HumanCheckSettings {
	settings := HumanCheckSettings{
		mode:      HumanCheckMode(p.str("HUMAN_CHECK_MODE", developmentDefault(environment, string(HumanCheckFixture)))),
		siteKey:   p.str("HUMAN_CHECK_SITE_KEY", ""),
		secretKey: secretKey,
	}
	if settings.mode == HumanCheckFixture && environment == EnvDevelopment {
		settings.siteKey = TurnstileTestSiteKey
		return settings
	}
	if settings.mode != HumanCheckTurnstile {
		p.errf("HUMAN_CHECK_MODE must be turnstile; fixture is permitted only in development")
	}
	if settings.siteKey == "" {
		p.errf("HUMAN_CHECK_SITE_KEY is required when HUMAN_CHECK_MODE=turnstile")
	}
	if settings.secretKey.IsEmpty() {
		p.errf("HUMAN_CHECK_SECRET_KEY is required when HUMAN_CHECK_MODE=turnstile")
	}
	if environment.IsProduction() {
		if turnstileTestKey.MatchString(settings.siteKey) {
			p.errf("HUMAN_CHECK_SITE_KEY is one of Cloudflare's published test keys, which production refuses")
		}
		if settings.UsesTestKeys() {
			p.errf("HUMAN_CHECK_SECRET_KEY is one of Cloudflare's published test keys, which production refuses")
		}
	}
	return settings
}

// EdgePurgeMode says who clears the stored copies of a deleted file.
type EdgePurgeMode string

const (
	// EdgePurgeNone is for a stack without Cloudflare in front of it, which is
	// development only: there is no copy to clear.
	EdgePurgeNone       EdgePurgeMode = "none"
	EdgePurgeCloudflare EdgePurgeMode = "cloudflare"
)

const cloudflareAPI = "https://api.cloudflare.com/client/v4"

var cloudflareZoneID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// EdgePurgeSettings is what the worker needs to have stored copies cleared.
type EdgePurgeSettings struct {
	mode     EdgePurgeMode
	endpoint string
	zoneID   string
	token    Secret
}

func (s EdgePurgeSettings) Mode() EdgePurgeMode { return s.mode }

// Endpoint is Cloudflare's API, or its stand-in in a rehearsal.
func (s EdgePurgeSettings) Endpoint() string { return s.endpoint }
func (s EdgePurgeSettings) ZoneID() string   { return s.zoneID }
func (s EdgePurgeSettings) Token() Secret    { return s.token }

func edgePurgeSettings(p *parser, environment Environment, token Secret) EdgePurgeSettings {
	settings := EdgePurgeSettings{
		mode:     EdgePurgeMode(p.str("EDGE_PURGE_MODE", developmentDefault(environment, string(EdgePurgeNone)))),
		endpoint: p.str("EDGE_PURGE_ENDPOINT", cloudflareAPI),
		zoneID:   p.str("CLOUDFLARE_ZONE_ID", ""),
		token:    token,
	}
	if settings.mode == EdgePurgeNone && environment == EnvDevelopment {
		return settings
	}
	if settings.mode != EdgePurgeCloudflare {
		p.errf("EDGE_PURGE_MODE must be cloudflare; none is permitted only in development")
	}
	if !cloudflareZoneID.MatchString(settings.zoneID) {
		p.errf("CLOUDFLARE_ZONE_ID must be the 32 characters of the zone when EDGE_PURGE_MODE=cloudflare")
	}
	if settings.token.IsEmpty() {
		p.errf("CLOUDFLARE_PURGE_TOKEN is required when EDGE_PURGE_MODE=cloudflare")
	}
	if environment.IsProduction() && settings.endpoint != cloudflareAPI {
		p.errf("EDGE_PURGE_ENDPOINT may not be set in production")
	} else if endpoint, err := url.Parse(settings.endpoint); err != nil || endpoint.Host == "" || endpoint.User != nil ||
		(endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		p.errf("EDGE_PURGE_ENDPOINT must be an absolute http(s) URL")
	}
	return settings
}
