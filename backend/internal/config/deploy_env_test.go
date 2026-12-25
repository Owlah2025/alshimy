package config

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// recordingSecrets is EnvSecretResolver that also remembers what it was asked for.
type recordingSecrets struct{ asked map[string]bool }

func (r recordingSecrets) Resolve(ref SecretRef) (Secret, error) {
	r.asked[ref.Name] = true
	return EnvSecretResolver{}.Resolve(ref)
}

// The names that the server has to know and the names that this package reads
// are written in two places, deploy/env and the code. A name in only one of them
// is a setting that somebody changes without any effect, or one that nobody
// gives (FR-022).
func TestDeployExamplesAndConfigurationKnowTheSameNames(t *testing.T) {
	asked := map[string]bool{}
	lookup := func(name string) (string, bool) {
		asked[name] = true
		return "", false
	}
	for _, role := range []string{"api", "worker"} {
		_, _ = LoadFrom(func(name string) (string, bool) {
			if value, given := map[string]string{
				"APP_ENV": "production", "SERVICE_ROLE": role, "HUMAN_CHECK_MODE": "turnstile", "EDGE_PURGE_MODE": "cloudflare",
			}[name]; given {
				asked[name] = true
				return value, true
			}
			return lookup(name)
		}, recordingSecrets{asked})
	}

	name := regexp.MustCompile(`(?m)^([A-Z0-9_]+)=`)
	given := map[string]bool{}
	for _, file := range []string{"app", "generated", "providers"} {
		text, err := os.ReadFile("../../../deploy/env/" + file + ".env.example")
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range name.FindAllStringSubmatch(string(text), -1) {
			if given[found[1]] {
				t.Errorf("%s stands in two examples", found[1])
			}
			given[found[1]] = true
		}
	}

	// Read by PostgreSQL and by Caddy, not by this package.
	elsewhere := []string{"POSTGRES_PASSWORD", "SITE_LISTED", "HSTS_MAX_AGE"}
	for found := range given {
		if !asked[found] && !slices.Contains(elsewhere, found) {
			t.Errorf("deploy/env has %s, which the configuration does not read", found)
		}
	}

	// Different for each service, so deploy/compose.yaml gives them.
	inCompose := []string{"SERVICE_ROLE", "EMAIL_ENABLED"}
	// Not given on the server, on purpose: the default is the production value,
	// or the setting belongs to development or to the rehearsal.
	byDefault := []string{
		"PORT", "CORS_ALLOW_CREDENTIALS", "READINESS_TIMEOUT", "HTTP_READ_TIMEOUT", "HTTP_WRITE_TIMEOUT", "HTTP_IDLE_TIMEOUT",
		"SHUTDOWN_TIMEOUT", "STUDENT_SESSION_IDLE_EXPIRY", "STUDENT_SESSION_ABSOLUTE_EXPIRY", "ADMIN_SESSION_IDLE_EXPIRY",
		"ADMIN_SESSION_ABSOLUTE_EXPIRY", "GENERAL_RECENT_AUTH_WINDOW", "HIGHEST_RISK_RECENT_AUTH_WINDOW",
		"SESSION_STALE_USE_WINDOW", "SITE_YOUTUBE_URL", "SITE_FACEBOOK_URL", "SITE_TELEGRAM_URL", "SITE_TELEGRAM_BOT_URL",
		"REDIS_USERNAME", "UPLOAD_URL_EXPIRY", "MAX_UPLOAD_SIZE_BYTES", "FFMPEG_BINARY_PATH", "FFPROBE_BINARY_PATH",
		"MEDIA_TRANSCODE_CONCURRENCY", "MEDIA_FREE_DISK_BYTES", "MEDIA_PROCESSING_TIMEOUT",
		"EMAIL_SMTP_ADDR", "EMAIL_FROM_NAME", "EMAIL_PROVIDER_TIMEOUT", "COMPROMISED_PASSWORD_TIMEOUT",
		"ANONYMOUS_SESSION_TTL", "VERIFICATION_TOKEN_TTL", "EMAIL_OTP_TTL", "PASSWORD_RESET_TOKEN_TTL",
		"ADMISSION_RATE_LIMIT_TIMEOUT", "LOGIN_PASSWORD_VERIFY_CONCURRENCY", "LOGIN_PASSWORD_VERIFY_QUEUE_CAPACITY",
		"LOGIN_PASSWORD_VERIFY_QUEUE_WAIT", "LOGIN_REQUEST_TIMEOUT", "EDGE_PURGE_ENDPOINT", "YOUTUBE_API_BASE_URL", "TELEGRAM_API_BASE_URL", "LIVE_CHECK_INTERVAL", "SYNC_INTERVAL",
	}
	// Old names, read only to refuse them.
	retired := []string{"UPLOAD_URL_EXPIRY_MINUTES", "SESSION_IDLE_EXPIRY", "SESSION_ABSOLUTE_EXPIRY", "RECENT_AUTH_WINDOW"}
	for found := range asked {
		if !given[found] && !slices.Contains(retired, found) && !slices.Contains(inCompose, found) && !slices.Contains(byDefault, found) {
			t.Errorf("the configuration reads %s, which deploy/env does not have", found)
		}
	}
	for _, left := range byDefault {
		if !asked[left] {
			t.Errorf("%s is on the list of defaults, but nobody reads it any more", left)
		}
	}
}
