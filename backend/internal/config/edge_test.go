package config

import (
	"strings"
	"testing"
)

const (
	testSiteKey   = "1x00000000000000000000AA"
	testSecretKey = "1x0000000000000000000000000000000AA"
	zoneID        = "0123456789abcdef0123456789abcdef"
)

// edgeCase is a line of "Rules in the code (new)" in
// specs/009-deployment/contracts/configuration.md. wantErr is the setting that
// the refusal names, or empty when the program starts.
type edgeCase struct {
	name    string
	set     map[string]string
	secret  string
	wantErr map[Environment]string
}

// everywhere is a refusal in all three environments.
func everywhere(setting string) map[Environment]string {
	return map[Environment]string{EnvDevelopment: setting, EnvStaging: setting, EnvProduction: setting}
}

func outsideDevelopment(setting string) map[Environment]string {
	return map[Environment]string{EnvStaging: setting, EnvProduction: setting}
}

func runEdgeCases(t *testing.T, role ServiceRole, secretName string, unset []string, cases []edgeCase) {
	t.Helper()
	for _, test := range cases {
		for _, environment := range []Environment{EnvDevelopment, EnvStaging, EnvProduction} {
			t.Run(test.name+"/"+string(environment), func(t *testing.T) {
				change := func(settings map[string]string, secrets MapSecretResolver) {
					settings["APP_ENV"], settings["SERVICE_ROLE"] = string(environment), string(role)
					if role == RoleWorker {
						withWorkerEmail(settings, secrets)
					}
					for _, name := range unset {
						delete(settings, name)
					}
					for name, value := range test.set {
						settings[name] = value
					}
					secrets[secretName] = test.secret
				}
				if want := test.wantErr[environment]; want != "" {
					wantErrContaining(t, change, want)
					return
				}
				mustLoad(t, change)
			})
		}
	}
}

// withWorkerEmail is the email that the production worker may not start without.
func withWorkerEmail(settings map[string]string, secrets MapSecretResolver) {
	settings["EMAIL_ENABLED"] = "true"
	settings["EMAIL_FROM_ADDRESS"] = "no-reply@alshimy.com"
	settings["OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION"] = "v1"
	secrets["EMAIL_API_KEY"] = "email-key"
	secrets["OUTBOX_PROTECTED_PAYLOAD_KEY"] = strings.Repeat("p", 32)
}

func TestHumanCheckRules(t *testing.T) {
	keys := func(site string) map[string]string {
		return map[string]string{"HUMAN_CHECK_MODE": "turnstile", "HUMAN_CHECK_SITE_KEY": site}
	}
	runEdgeCases(t, RoleAPI, "HUMAN_CHECK_SECRET_KEY", []string{"HUMAN_CHECK_MODE", "HUMAN_CHECK_SITE_KEY"}, []edgeCase{
		{name: "not set", wantErr: outsideDevelopment("HUMAN_CHECK_MODE")},
		{name: "fixture", set: map[string]string{"HUMAN_CHECK_MODE": "fixture"}, wantErr: outsideDevelopment("HUMAN_CHECK_MODE")},
		{name: "fixture with real keys", set: map[string]string{"HUMAN_CHECK_MODE": "fixture", "HUMAN_CHECK_SITE_KEY": "0x4site"},
			secret: "0x4secret", wantErr: outsideDevelopment("HUMAN_CHECK_MODE")},
		{name: "off", set: map[string]string{"HUMAN_CHECK_MODE": "off"}, secret: "0x4secret", wantErr: everywhere("HUMAN_CHECK_MODE")},
		{name: "real keys", set: keys("0x4site"), secret: "0x4secret"},
		{name: "test site key", set: keys(testSiteKey), secret: "0x4secret", wantErr: map[Environment]string{EnvProduction: "HUMAN_CHECK_SITE_KEY"}},
		{name: "test secret key", set: keys("0x4site"), secret: testSecretKey, wantErr: map[Environment]string{EnvProduction: "HUMAN_CHECK_SECRET_KEY"}},
		{name: "no site key", set: keys(""), secret: "0x4secret", wantErr: everywhere("HUMAN_CHECK_SITE_KEY")},
		{name: "no secret key", set: keys("0x4site"), wantErr: everywhere("HUMAN_CHECK_SECRET_KEY")},
	})
}

func TestEveryPublishedTurnstileTestKeyIsKnown(t *testing.T) {
	for _, key := range []string{
		"1x00000000000000000000AA", "2x00000000000000000000AB", "1x00000000000000000000BB",
		"2x00000000000000000000BB", "3x00000000000000000000FF",
		"1x0000000000000000000000000000000AA", "2x0000000000000000000000000000000AA", "3x0000000000000000000000000000000AA",
	} {
		if !(HumanCheckSettings{secretKey: NewSecret(key)}).UsesTestKeys() {
			t.Errorf("%s is not taken for a test key", key)
		}
	}
	for _, key := range []string{"", "0x4AAAAAAA", "0x00000000000000000000AA"} {
		if (HumanCheckSettings{secretKey: NewSecret(key)}).UsesTestKeys() {
			t.Errorf("%q is taken for a test key", key)
		}
	}
}

func TestDevelopmentFixtureShowsThePublishedSiteKey(t *testing.T) {
	check := mustLoad(t, func(settings map[string]string, secrets MapSecretResolver) {
		settings["APP_ENV"] = "development"
		delete(settings, "HUMAN_CHECK_MODE")
		delete(secrets, "HUMAN_CHECK_SECRET_KEY")
	}).HumanCheck()
	if check.Mode() != HumanCheckFixture || check.SiteKey() != testSiteKey {
		t.Fatalf("the default of development = %s, %s", check.Mode(), check.SiteKey())
	}
}

func TestEdgePurgeRules(t *testing.T) {
	cloudflare := func(more ...string) map[string]string {
		set := map[string]string{"EDGE_PURGE_MODE": "cloudflare", "CLOUDFLARE_ZONE_ID": zoneID}
		for i := 0; i < len(more); i += 2 {
			set[more[i]] = more[i+1]
		}
		return set
	}
	runEdgeCases(t, RoleWorker, "CLOUDFLARE_PURGE_TOKEN", nil, []edgeCase{
		{name: "not set", wantErr: outsideDevelopment("EDGE_PURGE_MODE")},
		{name: "none", set: map[string]string{"EDGE_PURGE_MODE": "none"}, wantErr: outsideDevelopment("EDGE_PURGE_MODE")},
		{name: "an unknown mode", set: cloudflare("EDGE_PURGE_MODE", "later"), secret: "token", wantErr: everywhere("EDGE_PURGE_MODE")},
		{name: "cloudflare", set: cloudflare(), secret: "token"},
		{name: "no zone", set: cloudflare("CLOUDFLARE_ZONE_ID", ""), secret: "token", wantErr: everywhere("CLOUDFLARE_ZONE_ID")},
		{name: "a name in place of the zone", set: cloudflare("CLOUDFLARE_ZONE_ID", "alshimy.com"), secret: "token", wantErr: everywhere("CLOUDFLARE_ZONE_ID")},
		{name: "no token", set: cloudflare(), wantErr: everywhere("CLOUDFLARE_PURGE_TOKEN")},
		{name: "another address", set: cloudflare("EDGE_PURGE_ENDPOINT", "http://cloudflare.test:8080/v4"), secret: "token",
			wantErr: map[Environment]string{EnvProduction: "EDGE_PURGE_ENDPOINT"}},
		{name: "no address", set: cloudflare("EDGE_PURGE_ENDPOINT", "cloudflare.test"), secret: "token", wantErr: everywhere("EDGE_PURGE_ENDPOINT")},
	})
}

// The API does not clear copies and the worker answers for no visitor, so
// neither is refused for what only the other one needs.
func TestEachProgramNeedsOnlyItsOwnEdgeSettings(t *testing.T) {
	mustLoad(t, nil)
	mustLoad(t, func(settings map[string]string, secrets MapSecretResolver) {
		settings["SERVICE_ROLE"] = "worker"
		withWorkerEmail(settings, secrets)
		delete(settings, "HUMAN_CHECK_MODE")
		delete(settings, "HUMAN_CHECK_SITE_KEY")
		delete(secrets, "HUMAN_CHECK_SECRET_KEY")
		settings["EDGE_PURGE_MODE"], settings["CLOUDFLARE_ZONE_ID"] = "cloudflare", zoneID
		secrets["CLOUDFLARE_PURGE_TOKEN"] = "token"
	})
}

type canaryResolver string

func (r canaryResolver) Resolve(SecretRef) (Secret, error) { return NewSecret(string(r)), nil }

// FR-022: a secret typed into the wrong line must not reach a log through the
// error that refuses it.
func TestAConfigurationErrorNeverRepeatsAValue(t *testing.T) {
	const canary = "canary-7f3a"
	for _, environment := range []Environment{canary, EnvDevelopment, EnvStaging, EnvProduction} {
		for _, role := range []ServiceRole{canary, RoleAPI, RoleWorker} {
			for _, enabled := range []string{canary, "true"} {
				lookup := func(key string) (string, bool) {
					switch key {
					case "APP_ENV":
						return string(environment), true
					case "SERVICE_ROLE":
						return string(role), true
					case "EMAIL_ENABLED", "STUDENT_REGISTRATION_ENABLED":
						return enabled, true
					}
					return canary, true
				}
				_, err := LoadFrom(lookup, canaryResolver(canary))
				if err == nil {
					t.Fatalf("%s/%s: a configuration of nonsense loads", environment, role)
				}
				if strings.Contains(err.Error(), canary) {
					t.Errorf("%s/%s: the error repeats a value: %v", environment, role, err)
				}
				if _, err := LoadEmailPreflightFrom(lookup, canaryResolver(canary)); err == nil || strings.Contains(err.Error(), canary) {
					t.Errorf("%s/%s: email preflight answers %v", environment, role, err)
				}
			}
		}
	}
}
