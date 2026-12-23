package humancheck

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

const (
	siteAddress = "https://alshimy.example"
	realSecret  = "0x4AAAAAAA-secret-canary"
	testSecret  = "1x0000000000000000000000000000000AA"
	token       = "token-canary"
	passed      = `{"success":true,"error-codes":[],"hostname":"alshimy.example","action":"signin"}`
)

func settings(t *testing.T, mode, secret string) config.HumanCheckSettings {
	t.Helper()
	cfg, err := config.LoadFrom(config.MapLookup(map[string]string{
		"APP_ENV": "development", "HUMAN_CHECK_MODE": mode, "HUMAN_CHECK_SITE_KEY": "0x4AAAAAAAsitekey",
		"REDIS_ADDR": "localhost:6379", "S3_ENDPOINT": "http://localhost:9000", "S3_BUCKET": "alshimy-test",
	}), config.MapSecretResolver{
		"HUMAN_CHECK_SECRET_KEY": secret, "DATABASE_URL": "postgres://x/y", "S3_ACCESS_KEY": "x", "S3_SECRET_KEY": "x",
	})
	if err != nil {
		t.Fatalf("loading the settings: %v", err)
	}
	return cfg.HumanCheck()
}

// turnstile starts a stand-in for Cloudflare and a checker that asks it.
func turnstile(t *testing.T, secret string, answer http.HandlerFunc) *Checker {
	t.Helper()
	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	checker, err := New(settings(t, "turnstile", secret), siteAddress)
	if err != nil {
		t.Fatal(err)
	}
	checker.endpoint = server.URL
	return checker
}

func says(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func failure(codes string) string {
	return `{"success":false,"error-codes":[` + codes + `]}`
}

func TestCheckReadsCloudflaresAnswer(t *testing.T) {
	for name, test := range map[string]struct {
		status int
		body   string
		want   Outcome
	}{
		"passed":                  {200, passed, Passed},
		"host in capitals":        {200, strings.Replace(passed, "alshimy.example", "Alshimy.Example", 1), Passed},
		"no token arrived":        {200, failure(`"missing-input-response"`), Refused},
		"refused":                 {200, failure(`"invalid-input-response"`), Refused},
		"spent":                   {200, failure(`"timeout-or-duplicate"`), Spent},
		"a code nobody knows":     {200, failure(`"something-new"`), Refused},
		"no secret arrived":       {400, failure(`"missing-input-secret"`), Misconfigured},
		"wrong secret":            {200, failure(`"invalid-input-secret"`), Misconfigured},
		"wrong secret and token":  {200, failure(`"invalid-input-response","invalid-input-secret"`), Misconfigured},
		"a request it can't read": {400, failure(`"bad-request"`), Misconfigured},
		"internal error":          {200, failure(`"internal-error"`), Unavailable},
		"another site":            {200, strings.Replace(passed, "alshimy.example", "evil.example", 1), WrongHost},
		"no site":                 {200, `{"success":true,"action":"signin"}`, WrongHost},
		"another form":            {200, strings.Replace(passed, "signin", "signup", 1), WrongAction},
		"no form":                 {200, `{"success":true,"hostname":"alshimy.example"}`, WrongAction},
		"an error page":           {502, "<html>bad gateway</html>", Unavailable},
		"nothing":                 {200, "", Unavailable},
		"an empty object":         {200, "{}", Unavailable},
		"passed with an error":    {200, `{"success":true,"error-codes":["x"],"hostname":"alshimy.example","action":"signin"}`, Unavailable},
		"too long to read":        {200, passed + strings.Repeat(" ", maxAnswer), Unavailable},
		"a redirect":              {302, "", Unavailable},
	} {
		t.Run(name, func(t *testing.T) {
			checker := turnstile(t, realSecret, says(test.status, test.body))
			if got := checker.Check(context.Background(), token, ActionSignIn, "203.0.113.7"); got != test.want {
				t.Errorf("Check = %s, want %s", got, test.want)
			}
		})
	}
}

// Cloudflare answers for its published test keys with the host example.com and
// without an action. Only then are the two not compared.
func TestOnlyTestKeysSkipTheComparison(t *testing.T) {
	answer := says(200, `{"success":true,"hostname":"example.com","error-codes":[]}`)
	if got := turnstile(t, testSecret, answer).Check(context.Background(), DummyToken, ActionReset, ""); got != Passed {
		t.Errorf("with a test key: %s", got)
	}
	if got := turnstile(t, realSecret, answer).Check(context.Background(), DummyToken, ActionReset, ""); got != WrongHost {
		t.Errorf("with a real key: %s", got)
	}
}

func TestATokenThatCannotBeRightIsNotSent(t *testing.T) {
	checker := turnstile(t, realSecret, func(http.ResponseWriter, *http.Request) { t.Error("Cloudflare was asked") })
	if got := checker.Check(context.Background(), "", ActionSignIn, ""); got != Missing {
		t.Errorf("no token: %s", got)
	}
	if got := checker.Check(context.Background(), strings.Repeat("a", maxToken+1), ActionSignIn, ""); got != Refused {
		t.Errorf("too long: %s", got)
	}
}

func TestCheckSendsWhatCloudflareNeeds(t *testing.T) {
	var got url.Values
	checker := turnstile(t, realSecret, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = r.PostForm
		says(200, passed)(w, r)
	})
	checker.Check(context.Background(), token, ActionSignIn, "203.0.113.7")
	if got.Get("secret") != realSecret || got.Get("response") != token || got.Get("remoteip") != "203.0.113.7" || got.Get("idempotency_key") == "" {
		t.Errorf("sent %v", got)
	}
}

func TestOneMoreTryWithTheSameKey(t *testing.T) {
	var mu sync.Mutex
	var keys []string
	for name, first := range map[string]http.HandlerFunc{
		"slow": func(_ http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		},
		"broken":         func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"internal error": says(200, failure(`"internal-error"`)),
	} {
		for _, recovers := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, recovers=%v", name, recovers), func(t *testing.T) {
				keys = nil
				checker := turnstile(t, realSecret, func(w http.ResponseWriter, r *http.Request) {
					_ = r.ParseForm()
					mu.Lock()
					keys = append(keys, r.PostForm.Get("idempotency_key"))
					second := len(keys) > 1
					mu.Unlock()
					if second && recovers {
						says(200, passed)(w, r)
						return
					}
					first(w, r)
				})
				checker.tryTimeout = 100 * time.Millisecond
				want := Unavailable
				if recovers {
					want = Passed
				}
				if got := checker.Check(context.Background(), token, ActionSignIn, ""); got != want {
					t.Errorf("Check = %s, want %s", got, want)
				}
				mu.Lock()
				defer mu.Unlock()
				if len(keys) != 2 || keys[0] != keys[1] {
					t.Errorf("the keys of the tries = %v, want the same one twice", keys)
				}
			})
		}
	}
}

func TestAnAnswerIsNotAskedForAgain(t *testing.T) {
	var asked atomic.Int32
	checker := turnstile(t, realSecret, func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		says(200, failure(`"timeout-or-duplicate"`))(w, r)
	})
	checker.Check(context.Background(), token, ActionSignIn, "")
	if asked.Load() != 1 {
		t.Errorf("Cloudflare was asked %d times", asked.Load())
	}
}

func TestChecksAtOnceAreBounded(t *testing.T) {
	var now, most atomic.Int32
	release := make(chan struct{})
	checker := turnstile(t, realSecret, func(w http.ResponseWriter, r *http.Request) {
		if n := now.Add(1); n > most.Load() {
			most.Store(n)
		}
		<-release
		now.Add(-1)
		says(200, passed)(w, r)
	})
	var group sync.WaitGroup
	for range maxConcurrent + 20 {
		group.Add(1)
		go func() {
			defer group.Done()
			if got := checker.Check(context.Background(), token, ActionSignIn, ""); got != Passed {
				t.Errorf("Check = %s", got)
			}
		}()
	}
	for deadline := time.Now().Add(2 * time.Second); now.Load() < maxConcurrent && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	group.Wait()
	if most.Load() != maxConcurrent {
		t.Errorf("%d checks at once, want %d", most.Load(), maxConcurrent)
	}
}

func TestTheFixtureKnowsOneToken(t *testing.T) {
	checker, err := New(settings(t, "fixture", ""), siteAddress)
	if err != nil {
		t.Fatal(err)
	}
	for given, want := range map[string]Outcome{
		DummyToken: Passed, "": Missing, "anything": Refused, DummyToken + " ": Refused,
		strings.ToLower(DummyToken): Refused, strings.Repeat("a", maxToken+1): Refused,
	} {
		if got := checker.Check(context.Background(), given, ActionSignUp, ""); got != want {
			t.Errorf("Check(%.30q) = %s, want %s", given, got, want)
		}
	}
}

func TestNewRefusesWhatCannotWork(t *testing.T) {
	if _, err := New(config.HumanCheckSettings{}, siteAddress); err == nil {
		t.Error("no settings are accepted")
	}
	if _, err := New(settings(t, "turnstile", realSecret), "alshimy.example"); err == nil {
		t.Error("a site without an address is accepted")
	}
}

func TestTheCheckerShowsNoSecret(t *testing.T) {
	checker := turnstile(t, realSecret, says(200, failure(`"invalid-input-secret"`)))
	outcome := checker.Check(context.Background(), token, ActionSignIn, "")
	for _, text := range []string{fmt.Sprintf("%+v", checker), fmt.Sprintf("%#v", checker), fmt.Sprint(outcome)} {
		if strings.Contains(text, "canary") {
			t.Errorf("a secret or token is printed: %.200s", text)
		}
	}
}
