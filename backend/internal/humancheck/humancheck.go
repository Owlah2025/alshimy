// Package humancheck asks Cloudflare Turnstile whether the visitor of a form is
// a person (spec 009, FR-012 to FR-016, research R6).
//
// The browser sends a token that Cloudflare gave it. A token is good for five
// minutes, once, and for one form.
package humancheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

// Action is the form a token was made on.
type Action string

const (
	ActionSignIn Action = "signin"
	ActionSignUp Action = "signup"
	ActionVerify Action = "verify"
	ActionReset  Action = "reset"
	ActionAsk    Action = "ask"
)

// Outcome is the result of one check, in the words of the request log. It
// carries nothing that the visitor or Cloudflare sent.
type Outcome string

const (
	Passed      Outcome = "passed"
	Missing     Outcome = "missing"
	Refused     Outcome = "refused"
	Spent       Outcome = "spent"
	WrongAction Outcome = "wrong_action"
	WrongHost   Outcome = "wrong_host"
	// Unavailable and Misconfigured say nothing about the visitor: Cloudflare
	// did not answer, or it does not accept our own key.
	Unavailable   Outcome = "unavailable"
	Misconfigured Outcome = "misconfigured"
)

const (
	siteverify = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	// DummyToken is what Cloudflare's published test site keys produce
	// (https://developers.cloudflare.com/turnstile/troubleshooting/testing/).
	DummyToken = "XXXX.DUMMY.TOKEN.XXXX"

	maxToken      = 2048
	maxAnswer     = 16 << 10
	maxConcurrent = 32
	tryTimeout    = 3 * time.Second
	tries         = 2
)

// Checker verifies tokens for one site.
type Checker struct {
	fixture    bool
	secretKey  config.Secret
	hostname   string
	compare    bool
	endpoint   string
	client     *http.Client
	slots      chan struct{}
	tryTimeout time.Duration
}

// New builds the checker that the configuration asks for. publicOrigin is the
// site's address: a token that was made on another site is refused.
func New(settings config.HumanCheckSettings, publicOrigin string) (*Checker, error) {
	switch settings.Mode() {
	case config.HumanCheckFixture:
		return &Checker{fixture: true}, nil
	case config.HumanCheckTurnstile:
	default:
		return nil, errors.New("the human check is not configured")
	}
	if settings.SecretKey().IsEmpty() {
		return nil, errors.New("the human check needs its secret key")
	}
	origin, err := url.Parse(publicOrigin)
	if err != nil || origin.Hostname() == "" {
		return nil, errors.New("the human check needs the site's address")
	}
	return &Checker{
		secretKey: settings.SecretKey(),
		hostname:  origin.Hostname(),
		compare:   !settings.UsesTestKeys(),
		endpoint:  siteverify,
		client: &http.Client{
			// The address is fixed. Following a redirect would send the secret
			// key to whatever host the answer named.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		slots:      make(chan struct{}, maxConcurrent),
		tryTimeout: tryTimeout,
	}, nil
}

// Format keeps the secret key out of every way to print a Checker. The key's own
// redaction does not help here: fmt reads an unexported field without asking it.
func (*Checker) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, "humancheck.Checker") }

// Check says whether token was given to a person on the form of this action.
// address is the visitor's, as the web server in front reported it.
func (c *Checker) Check(ctx context.Context, token string, action Action, address string) Outcome {
	switch {
	case token == "":
		return Missing
	case len(token) > maxToken:
		return Refused
	case c.fixture:
		if token != DummyToken {
			return Refused
		}
		return Passed
	}

	form := url.Values{
		"response": {token},
		"remoteip": {address},
		// The same key on the second try: Cloudflare then answers for the first
		// one again instead of calling the token spent.
		"idempotency_key": {uuid.NewString()},
	}
	for try := 0; try < tries; try++ {
		answer, ok := c.ask(ctx, form)
		if !ok {
			continue
		}
		return c.judge(answer, action)
	}
	return Unavailable
}

type siteverifyAnswer struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
	Hostname   string   `json:"hostname"`
	Action     string   `json:"action"`
}

// ask sends one request. It reports false when there is no answer that says
// anything about the token. The error behind it is dropped on purpose: the
// request holds the token and the secret key.
func (c *Checker) ask(ctx context.Context, form url.Values) (siteverifyAnswer, bool) {
	var none siteverifyAnswer
	ctx, cancel := context.WithTimeout(ctx, c.tryTimeout)
	defer cancel()

	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return none, false
	}

	// alshimy:turnstile-secret-boundary — read once a try, into the body of this
	// request and nowhere else.
	form.Set("secret", c.secretKey.Expose())
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	form.Del("secret")
	if err != nil {
		return none, false
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.client.Do(request)
	if err != nil {
		return none, false
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer+1))
	if err != nil || len(body) > maxAnswer {
		return none, false
	}
	// The status is not asked: an answer that names a wrong key is not a 200.
	// What counts is a readable answer that either passes or says why not.
	var answer siteverifyAnswer
	if err := json.Unmarshal(body, &answer); err != nil || answer.Success == (len(answer.ErrorCodes) > 0) {
		return none, false
	}
	for _, code := range answer.ErrorCodes {
		if code == "internal-error" {
			return none, false
		}
	}
	return answer, true
}

func (c *Checker) judge(answer siteverifyAnswer, action Action) Outcome {
	if !answer.Success {
		outcome := Refused
		for _, code := range answer.ErrorCodes {
			switch code {
			case "missing-input-secret", "invalid-input-secret", "bad-request":
				return Misconfigured
			case "timeout-or-duplicate":
				outcome = Spent
			}
		}
		return outcome
	}
	if !c.compare {
		return Passed
	}
	if !strings.EqualFold(answer.Hostname, c.hostname) {
		return WrongHost
	}
	if answer.Action != string(action) {
		return WrongAction
	}
	return Passed
}
