package config

import (
	"errors"
	"net/url"
)

// Development defaults for the public media bucket (spec 002, T002). They name
// the bucket the local compose stack creates with anonymous read; every other
// environment must set both values explicitly.
const (
	DevelopmentPublicBucket       = "alshimy-public"
	DevelopmentPublicMediaBaseURL = "http://localhost:9000/alshimy-public"
)

// developmentDefault returns value in development and nothing elsewhere, so a
// production deployment that forgets the setting fails validation instead of
// pointing at a local address.
func developmentDefault(environment Environment, value string) string {
	if environment == EnvDevelopment {
		return value
	}
	return ""
}

// validatePublicMediaBaseURL accepts an absolute http(s) URL with an optional
// path prefix and no credentials, query or fragment. Outside development it
// must be https, because the browser loads published audio and PDFs from it.
func validatePublicMediaBaseURL(raw string, environment Environment) error {
	if raw == "" {
		return errors.New("is required outside development")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("must be an absolute http(s) URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("must not contain credentials, a query or a fragment")
	}
	if environment != EnvDevelopment && parsed.Scheme != "https" {
		return errors.New("must use HTTPS outside development")
	}
	return nil
}
