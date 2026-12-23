package config

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestYouTubeDefaultsWithoutAKey(t *testing.T) {
	for _, environment := range []string{"development", "staging", "production"} {
		t.Run(environment, func(t *testing.T) {
			settings := mustLoad(t, func(s map[string]string, _ MapSecretResolver) { s["APP_ENV"] = environment }).YouTube()
			if settings.Connected() {
				t.Error("a site without a key says that YouTube is connected")
			}
			if settings.APIBaseURL() != GoogleYouTubeAPIBaseURL {
				t.Errorf("address = %q", settings.APIBaseURL())
			}
			if settings.LiveCheckInterval() != 90*time.Second || settings.SyncInterval() != 30*time.Minute {
				t.Errorf("intervals = %s, %s", settings.LiveCheckInterval(), settings.SyncInterval())
			}
		})
	}
}

func TestYouTubeKeyIsASecret(t *testing.T) {
	const canary = "youtube-key-canary"
	cfg := mustLoad(t, func(_ map[string]string, secrets MapSecretResolver) { secrets["YOUTUBE_API_KEY"] = canary })
	if !cfg.YouTube().Connected() {
		t.Fatal("the key was not read")
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if strings.Contains(fmt.Sprintf(format, cfg.YouTube().APIKey()), canary) {
			t.Errorf("%s prints the key", format)
		}
	}
}

func TestYouTubeAddress(t *testing.T) {
	const fake = "http://127.0.0.1:9911/youtube/v3"
	for _, environment := range []string{"staging", "production"} {
		wantErrContaining(t, func(s map[string]string, _ MapSecretResolver) {
			s["APP_ENV"] = environment
			s["YOUTUBE_API_BASE_URL"] = fake
		}, "YOUTUBE_API_BASE_URL")
	}
	cfg := mustLoad(t, func(s map[string]string, _ MapSecretResolver) {
		s["APP_ENV"] = "development"
		s["YOUTUBE_API_BASE_URL"] = fake
	})
	if cfg.YouTube().APIBaseURL() != fake {
		t.Errorf("address = %q", cfg.YouTube().APIBaseURL())
	}
	for _, bad := range []string{"ftp://127.0.0.1", "/youtube", "http://a:b@127.0.0.1", "http://127.0.0.1?key=1", "http://127.0.0.1/"} {
		wantErrContaining(t, func(s map[string]string, _ MapSecretResolver) {
			s["APP_ENV"] = "development"
			s["YOUTUBE_API_BASE_URL"] = bad
		}, "YOUTUBE_API_BASE_URL")
	}
}

func TestYouTubeIntervals(t *testing.T) {
	for _, test := range []struct {
		name, value, environment string
		ok                       bool
	}{
		{"LIVE_CHECK_INTERVAL", "60s", "production", true},
		{"LIVE_CHECK_INTERVAL", "120s", "production", true},
		{"LIVE_CHECK_INTERVAL", "59s", "production", false},
		{"LIVE_CHECK_INTERVAL", "59s", "staging", false},
		{"LIVE_CHECK_INTERVAL", "1s", "development", true},
		{"LIVE_CHECK_INTERVAL", "0s", "development", false},
		{"LIVE_CHECK_INTERVAL", "121s", "production", false},
		{"LIVE_CHECK_INTERVAL", "121s", "development", false},
		{"SYNC_INTERVAL", "10m", "production", true},
		{"SYNC_INTERVAL", "60m", "production", true},
		{"SYNC_INTERVAL", "9m", "production", false},
		{"SYNC_INTERVAL", "9m", "staging", false},
		{"SYNC_INTERVAL", "1s", "development", true},
		{"SYNC_INTERVAL", "-1s", "development", false},
		{"SYNC_INTERVAL", "61m", "production", false},
	} {
		t.Run(test.name+" "+test.value+" "+test.environment, func(t *testing.T) {
			mutate := func(s map[string]string, _ MapSecretResolver) {
				s["APP_ENV"] = test.environment
				s[test.name] = test.value
			}
			if test.ok {
				mustLoad(t, mutate)
			} else {
				wantErrContaining(t, mutate, test.name)
			}
		})
	}
}
