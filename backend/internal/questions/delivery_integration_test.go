//go:build integration

package questions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/email"
)

// letter is an email that arrived.
type letter struct {
	key, to, subject, text, html, body string
	at                                 time.Time
}

// resend answers as the pages of Resend describe it. It stands behind the real
// adapter, in the place of the network.
type resend struct {
	*fixture
	courier *Courier
	mu      sync.Mutex
	calls   int
	arrived []letter
	// says is the answer of the service, and nil to take the email.
	says func(call int) (*http.Response, error)
	// during runs while the service has the email and nobody knows it yet.
	during func()
	// killed is where the worker ends: "before", "during" or "after" the call.
	killed string
	called bool
}

func refusal(status int, name string, headers ...string) *http.Response {
	response := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"name":"` + name + `","message":"asker@example.com"}`))}
	for i := 0; i+1 < len(headers); i += 2 {
		response.Header.Set(headers[i], headers[i+1])
	}
	return response
}

func (r *resend) RoundTrip(request *http.Request) (*http.Response, error) {
	if r.killed == "before" {
		runtime.Goexit()
	}
	response, err := r.answer(request)
	r.called = true
	if r.killed == "during" {
		runtime.Goexit()
	}
	return response, err
}

func (r *resend) answer(request *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	if r.says != nil {
		if response, err := r.says(r.calls); response != nil || err != nil {
			return response, err
		}
	}
	key := request.Header.Get("Idempotency-Key")
	for _, earlier := range r.arrived {
		switch {
		case earlier.key != key || r.now.Sub(earlier.at) >= email.ProviderIdempotencyWindow:
		case earlier.body != string(body):
			return refusal(http.StatusConflict, "invalid_idempotent_request"), nil
		default:
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":"known"}`))}, nil
		}
	}
	var sent struct {
		To                  []string
		Subject, Text, HTML string
	}
	if err := json.Unmarshal(body, &sent); err != nil {
		return nil, err
	}
	r.arrived = append(r.arrived, letter{key, strings.Join(sent.To, ","), sent.Subject, sent.Text, sent.HTML, string(body), r.now})
	if r.during != nil {
		r.during()
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"id":"new"}`))}, nil
}

// newResend is a courier with its service, and no limit of a day.
func newResend(f *fixture) *resend {
	f.Helper()
	service := &resend{fixture: f}
	service.courier = service.another(f.links)
	return service
}

// another is one more courier with the same service.
func (r *resend) another(links *Links) *Courier {
	r.Helper()
	sender, err := email.NewResendSender(email.ResendOptions{APIKey: config.NewSecret("key"), Timeout: time.Second, HTTPClient: &http.Client{Transport: r}})
	if err != nil {
		r.Fatal(err)
	}
	renderer, err := email.NewRenderer(email.RendererOptions{PublicOrigin: "https://alshimy.example.com", FromAddress: "no-reply@example.com", FromName: "موقع تجريبي"})
	if err != nil {
		r.Fatal(err)
	}
	courier, err := NewCourier(r.pool, links, &Post{Sender: sender, Renderer: renderer}, nil)
	if err != nil {
		r.Fatal(err)
	}
	courier.clock = func(context.Context) (time.Time, error) {
		if r.killed == "after" && r.called {
			runtime.Goexit()
		}
		return r.now, nil
	}
	return courier
}

// deliver works until nothing is due, and says how much there was.
func (r *resend) deliver() int {
	r.Helper()
	for n := 0; ; n++ {
		found, err := r.courier.Deliver(r.ctx)
		if err != nil {
			r.Fatalf("delivering: %v", err)
		}
		if !found {
			return n
		}
	}
}

// kill lets a worker begin and ends it there.
func (r *resend) kill(where string) {
	r.Helper()
	survived := false
	done := make(chan struct{})
	r.killed, r.called = where, false
	go func() {
		defer close(done)
		_, _ = r.courier.Deliver(r.ctx)
		survived = true
	}()
	<-done
	r.killed = ""
	if survived {
		r.Fatalf("the worker did not end %s the call", where)
	}
}

// onItsWay sends an answer in writing. Each question is a second younger than the
// one before.
func (r *resend) onItsWay(admin content.Actor, text string) Question {
	r.Helper()
	r.now = r.now.Add(time.Second)
	question := r.asked(admin, nil)
	return r.saved(r.service.Send(r.ctx, admin, question.ID, 1, written(text)))
}

// state is the last sending of a question in one line.
func (r *resend) state(question string) string {
	r.Helper()
	var status string
	var reason *string
	var tries int
	var next time.Time
	if err := r.pool.QueryRow(r.ctx, `
		SELECT status, reason, attempts, next_attempt_at FROM answer_deliveries
		 WHERE question_id = $1::uuid ORDER BY created_at DESC, status = 'cancelled', id DESC LIMIT 1`, question).Scan(&status, &reason, &tries, &next); err != nil {
		r.Fatal(err)
	}
	line := fmt.Sprintf("%s, %d failed", status, tries)
	if reason != nil {
		line += ", " + *reason
	}
	if status == "waiting" {
		line += ", in " + next.Sub(r.now).String()
	}
	return line
}

func (r *resend) want(question, state string) {
	r.Helper()
	if got := r.state(question); got != state {
		r.Errorf("the sending is %q, want %q", got, state)
	}
}

// FR-023, FR-027: one email for one answer, with a link that opens it.
func TestAnAnswerArrivesByEmail(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	admin := f.admin("مشرف تجريبي")
	lesson, _ := f.lessons()
	voice, minute := f.recording(), 760
	question := f.asked(admin, nil)
	f.saved(f.service.Send(f.ctx, admin, question.ID, 1, Draft{Text: "[نص رد الشيخ]", VoiceID: &voice, ItemID: &lesson, ItemAtSec: &minute, Visibility: ForAsker}))

	if n := r.deliver(); n != 1 || len(r.arrived) != 1 {
		t.Fatalf("%d sendings, %d emails", n, len(r.arrived))
	}
	r.want(question.ID, "sent, 0 failed")
	got := r.arrived[0]
	var address, body, id string
	if err := f.pool.QueryRow(f.ctx, `
		SELECT q.email, q.body, d.id::text FROM questions q JOIN answer_deliveries d ON d.question_id = q.id WHERE q.id = $1::uuid`, question.ID).Scan(&address, &body, &id); err != nil {
		t.Fatal(err)
	}
	if got.to != address || got.subject != "وصل الرد على سؤالك "+question.Code || got.key != "alshimy-answer/"+id {
		t.Errorf("%s, %s, %s", got.to, got.subject, got.key)
	}
	for _, part := range []string{"[نص رد الشيخ]", "فيه كمان رد صوتي (1:48).", "درس تجريبي، من الدقيقة 12:40", "https://alshimy.example.com/series/%D8%B3"} {
		if !strings.Contains(got.text, part) {
			t.Errorf("the email has no %s:\n%s", part, got.text)
		}
	}
	for _, private := range []string{body, "سائل تجريبي", address, "voice/", question.ID} {
		if strings.Contains(got.text+got.html+got.subject, private) {
			t.Errorf("the email has %q", private)
		}
	}
	_, rest, found := strings.Cut(got.text, "https://alshimy.example.com/ask/track/")
	token, _, _ := strings.Cut(rest, "\n")
	if page, err := f.service.Track(f.ctx, token); !found || err != nil || page.Code != question.Code || page.Delivery == nil || page.Delivery.State != DeliverySent {
		t.Errorf("the link opens %+v, %v", page, err)
	}

	// Sent again by an admin, it is another email.
	again := f.saved(f.service.SendAgain(f.ctx, admin, question.ID, 2))
	if n := r.deliver(); n != 1 || len(r.arrived) != 2 || r.arrived[1].key == got.key || len(again.Deliveries) != 2 {
		t.Errorf("sent again: %d sendings, %d emails", n, len(r.arrived))
	}
}

// FR-024: three more tries with growing pauses, and then no more.
func TestTheTriesOfASending(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	question := r.onItsWay(f.admin("مشرف تجريبي"), "[نص رد الشيخ]")
	r.says = func(int) (*http.Response, error) { return refusal(http.StatusBadGateway, "application_error"), nil }

	for tries, pause := range []time.Duration{5 * time.Minute, 30 * time.Minute, 3 * time.Hour} {
		if n := r.deliver(); n != 1 {
			t.Fatalf("try %d: %d sendings", tries+1, n)
		}
		r.want(question.ID, fmt.Sprintf("waiting, %d failed, service, in %s", tries+1, pause))
		f.now = f.now.Add(pause - time.Second)
		if n := r.deliver(); n != 0 {
			t.Errorf("try %d came too early", tries+2)
		}
		f.now = f.now.Add(time.Second)
	}
	r.deliver()
	r.want(question.ID, "failed, 4 failed, service")
	f.now = f.now.Add(48 * time.Hour)
	if n := r.deliver(); n != 0 || r.calls != 4 {
		t.Errorf("%d calls", r.calls)
	}
	// The way out of the panel (FR-024).
	r.says = nil
	f.saved(f.service.SendAgain(f.ctx, f.admin("مشرف تجريبي"), question.ID, 2))
	r.deliver()
	r.want(question.ID, "sent, 0 failed")
}

// contracts/delivery.md: what each answer of the service leads to.
func TestWhatTheServiceSays(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	admin := f.admin("مشرف تجريبي")
	for name, step := range map[string]struct {
		says *http.Response
		err  error
		want string
	}{
		"no connection":          {nil, errors.New("dial tcp"), "waiting, 1 failed, network, in 5m0s"},
		"no answer":              {nil, context.DeadlineExceeded, "waiting, 1 failed, timeout, in 5m0s"},
		"a fault":                {refusal(500, "internal_server_error"), nil, "waiting, 1 failed, service, in 5m0s"},
		"not what was agreed":    {refusal(200, "x"), nil, "waiting, 1 failed, service, in 5m0s"},
		"another address":        {refusal(307, "x", "Location", "https://example.com"), nil, "waiting, 1 failed, service, in 5m0s"},
		"the message is refused": {refusal(422, "validation_error"), nil, "failed, 1 failed, email_refused"},
		"no such address":        {refusal(400, "invalid_parameter"), nil, "failed, 1 failed, email_refused"},
		"no key":                 {refusal(401, "missing_api_key"), nil, "waiting, 1 failed, email_key, in 5m0s"},
		"a key that ended":       {refusal(403, "invalid_api_key"), nil, "waiting, 1 failed, email_key, in 5m0s"},
		"a domain that ended":    {refusal(403, "validation_error"), nil, "waiting, 1 failed, email_key, in 5m0s"},
		"the key is at work":     {refusal(409, "concurrent_idempotent_requests"), nil, "waiting, 1 failed, service, in 5m0s"},
		"the key is known":       {refusal(409, "invalid_idempotent_request"), nil, "sent, 0 failed"},
		"too fast":               {refusal(429, "rate_limit_exceeded"), nil, "waiting, 0 failed, slow_down, in 1s"},
		"too fast, for a while":  {refusal(429, "rate_limit_exceeded", "Retry-After", "17"), nil, "waiting, 0 failed, slow_down, in 17s"},
	} {
		question := r.onItsWay(admin, "[نص رد الشيخ]")
		r.says = func(int) (*http.Response, error) { return step.says, step.err }
		if _, err := r.courier.Deliver(f.ctx); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if got := r.state(question.ID); got != step.want {
			t.Errorf("%s: %q, want %q", name, got, step.want)
		}
		f.exec(`UPDATE answer_deliveries SET status = 'cancelled' WHERE status = 'waiting'`)
	}
	if len(r.arrived) != 0 {
		t.Errorf("%d emails", len(r.arrived))
	}

	// Who is told to wait for a whole day has a failure like any other.
	question := r.onItsWay(admin, "[نص رد الشيخ]")
	r.says = func(int) (*http.Response, error) { return refusal(429, "rate_limit_exceeded"), nil }
	f.now = f.now.Add(24*time.Hour - time.Second)
	_, _ = r.courier.Deliver(f.ctx)
	r.want(question.ID, "waiting, 0 failed, slow_down, in 1s")
	f.now = f.now.Add(time.Second)
	_, _ = r.courier.Deliver(f.ctx)
	r.want(question.ID, "waiting, 1 failed, slow_down, in 5m0s")
}

// FR-025, SC-006: a worker that is killed anywhere leads to one email.
func TestAKilledWorkerSendsNothingTwice(t *testing.T) {
	const each = 100
	f := newFixture(t)
	r := newResend(f)
	admin := f.admin("مشرف تجريبي")
	lesson, _ := f.lessons()
	for _, where := range []string{"before", "during", "after"} {
		for later, wait := range map[string]time.Duration{"in the same hour": 5 * time.Minute, "after 23 hours": 23 * time.Hour} {
			r.arrived, r.calls = nil, 0
			f.exec(`DELETE FROM questions`)
			for range each / 2 {
				f.now = f.now.Add(time.Second)
				question := f.asked(admin, nil)
				f.saved(f.service.Send(f.ctx, admin, question.ID, 1, Draft{Text: "[نص رد الشيخ]", ItemID: &lesson, Visibility: ForAsker}))
				r.kill(where)
			}
			if where != "before" && len(r.arrived) != each/2 {
				t.Fatalf("killed %s the call: %d arrived", where, len(r.arrived))
			}
			if n := r.deliver(); n != 0 {
				t.Errorf("killed %s the call: %d were taken from a worker that may be at work", where, n)
			}
			// The lesson has another name meanwhile, so the email looks different.
			f.exec(`UPDATE items SET title = title || ' جديد' WHERE id = $1::uuid`, lesson)
			f.now = f.now.Add(wait)
			r.deliver()
			f.now = f.now.Add(5 * time.Minute)
			r.deliver()
			if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE status = 'sent' AND attempts = 1`); n != each/2 {
				t.Errorf("killed %s the call, %s: %d of %d are sent", where, later, n, each/2)
			}
			receivers := map[string]int{}
			for _, one := range r.arrived {
				receivers[one.to]++
				if receivers[one.to] > 1 {
					t.Errorf("killed %s the call, %s: an email arrived twice", where, later)
				}
			}
			if len(receivers) != each/2 {
				t.Errorf("killed %s the call, %s: %d of %d arrived", where, later, len(receivers), each/2)
			}
		}
	}
}

// Two workers, and one that comes back after its time.
func TestSeveralCouriers(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	admin := f.admin("مشرف تجريبي")
	for range 30 {
		r.onItsWay(admin, "[نص رد الشيخ]")
	}
	var working sync.WaitGroup
	for range 4 {
		courier := r.another(f.links)
		working.Go(func() {
			for {
				if found, err := courier.Deliver(f.ctx); err != nil || !found {
					if err != nil {
						t.Error(err)
					}
					return
				}
			}
		})
	}
	working.Wait()
	if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE status = 'sent' AND attempts = 0`); n != 30 || r.calls != 30 {
		t.Errorf("%d are sent with %d calls", n, r.calls)
	}

	question := r.onItsWay(admin, "[نص رد الشيخ]")
	held, found, err := r.courier.take(f.ctx, f.now, []string{"email"})
	if err != nil || !found {
		t.Fatal(found, err)
	}
	f.now = f.now.Add(lease)
	r.deliver()
	f.now = f.now.Add(5 * time.Minute)
	r.deliver()
	r.want(question.ID, "sent, 1 failed")
	for _, late := range []outcome{{kind: delivered}, {kind: refusedForGood, reason: reasonEmailRefused}, {kind: tryFailed, reason: reasonNetwork}, {kind: stopped}} {
		if err := r.courier.close(f.ctx, held, late, f.now); err != nil {
			t.Error(err)
		}
		r.want(question.ID, "sent, 1 failed")
	}
}

// FR-015: a changed answer takes the place of the one that was on its way.
func TestAnAnswerThatIsChangedOnItsWay(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	admin := f.admin("مشرف تجريبي")

	waiting := r.onItsWay(admin, "[النص القديم]")
	f.saved(f.service.Change(f.ctx, admin, waiting.ID, 2, written("[النص الجديد]"), false))
	if n := r.deliver(); n != 1 || len(r.arrived) != 1 || !strings.Contains(r.arrived[0].text, "[النص الجديد]") {
		t.Fatalf("%d sendings, %+v", n, r.arrived)
	}

	calling := r.onItsWay(admin, "[النص القديم]")
	r.during = func() {
		r.during = nil
		f.saved(f.service.Change(f.ctx, admin, calling.ID, 2, written("[النص الأخير]"), false))
	}
	r.deliver()
	r.want(calling.ID, "sent, 0 failed")
	if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE question_id = $1::uuid AND status = 'cancelled'`, calling.ID); n != 1 {
		t.Errorf("%d sendings were stopped", n)
	}
	if last := r.arrived[len(r.arrived)-1]; len(r.arrived) != 3 || !strings.Contains(last.text, "[النص الأخير]") {
		t.Errorf("the last of %d emails is %s", len(r.arrived), last.text)
	}
}

// Nothing goes to somebody whose details were deleted meanwhile.
func TestAnAnswerWhoseAskerIsForgotten(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	question := r.onItsWay(f.admin("مشرف تجريبي"), "[نص رد الشيخ]")
	f.exec(`UPDATE questions SET email = NULL, name = NULL, personal_deleted_at = now() WHERE id = $1::uuid`, question.ID)
	r.deliver()
	r.want(question.ID, "cancelled, 0 failed")
	if r.calls != 0 {
		t.Error("somebody was written to")
	}
}

// Research R4: after a change of the key the email has a link that opens.
func TestTheLinkAfterAChangeOfTheKey(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	admin := f.admin("مشرف تجريبي")
	question := r.onItsWay(admin, "[نص رد الشيخ]")
	old := f.links.Track(uuid.MustParse(question.ID))
	if _, err := f.service.Track(f.ctx, old); err != nil {
		t.Fatal(err)
	}
	links, err := NewLinks(config.NewSecret(strings.Repeat("6b", 32)))
	if err != nil {
		t.Fatal(err)
	}
	r.courier = r.another(links)
	r.deliver()
	fresh := links.Track(uuid.MustParse(question.ID))
	if len(r.arrived) != 1 || !strings.Contains(r.arrived[0].text, "/ask/track/"+fresh+"\n") {
		t.Fatalf("%+v", r.arrived)
	}
	if page, err := f.service.Track(f.ctx, fresh); err != nil || page.Code != question.Code {
		t.Errorf("the new link opens %+v, %v", page, err)
	}
	if _, err := f.service.Track(f.ctx, old); !errors.Is(err, ErrNoQuestion) {
		t.Errorf("the old link: %v", err)
	}
}

// codes stores emails with a code, as the kept worker leaves them.
func (r *resend) codes(n int, provider, status string, at time.Time) {
	r.Helper()
	stamp := "'" + at.UTC().Format(time.RFC3339) + "'"
	accepted, message := "NULL", "NULL"
	if status == "ACCEPTED" {
		accepted, message = stamp, "'id'"
	}
	r.replica(fmt.Sprintf(`
		INSERT INTO transactional_email_deliveries (event_id, template_contract, locale, provider, status, next_attempt_at, accepted_at, provider_message_id)
		SELECT gen_random_uuid(), 'code', 'ar', '%s', '%s', %s, %s, %s FROM generate_series(1, %d)`, provider, status, stamp, accepted, message, n))
}

func (r *resend) subjects() []string {
	var all []string
	for _, one := range r.arrived {
		all = append(all, strings.TrimPrefix(one.subject, "وصل الرد على سؤالك "))
	}
	return all
}

// FR-026, SC-007: answers end 20 emails before the day's limit and go on at
// midnight UTC, in their order.
func TestTheEmailsOfADay(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	admin := f.admin("مشرف تجريبي")
	r.courier.post.DailyLimit = 100
	const lastSecond = 14*time.Hour - time.Second // From noon in Cairo to midnight UTC.
	noon := f.now
	for _, day := range []struct{ codes, answers, sent int }{{0, 79, 79}, {0, 80, 80}, {0, 81, 80}, {1, 80, 79}, {30, 60, 50}, {95, 2, 0}} {
		name := fmt.Sprintf("%d codes and %d answers", day.codes, day.answers)
		f.now, r.arrived, r.calls = noon, nil, 0
		f.exec(`DELETE FROM questions`)
		f.replica(`DELETE FROM transactional_email_deliveries`)
		r.codes(day.codes, "resend", "ACCEPTED", noon.Add(-10*time.Hour))
		r.codes(40, "resend", "ACCEPTED", noon.Add(-10*time.Hour-time.Second))
		var asked []string
		for range day.answers {
			asked = append(asked, r.onItsWay(admin, "[نص رد الشيخ]").Code)
		}
		r.deliver()
		if !slices.Equal(r.subjects(), asked[:day.sent]) || r.calls != day.sent {
			t.Errorf("%s: %d calls, %d arrived", name, r.calls, len(r.arrived))
		}
		waiting := day.answers - day.sent
		if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE status = 'waiting' AND reason = 'daily_limit' AND attempts = 0`); n != waiting {
			t.Errorf("%s: %d wait for tomorrow, want %d", name, n, waiting)
		}
		f.now = noon.Add(lastSecond)
		if r.deliver(); r.calls != day.sent {
			t.Errorf("%s: more went out on the same day", name)
		}
		f.now = noon.Add(lastSecond + time.Second)
		r.deliver()
		if !slices.Equal(r.subjects(), asked) {
			t.Errorf("%s: %d arrived after midnight, or in another order", name, len(r.arrived))
		}
		if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE status = 'sent' AND reason IS NULL AND attempts = 0`); n != day.answers {
			t.Errorf("%s: %d are sent", name, n)
		}
	}
}

// Codes come first (BR-T4).
func TestAnAnswerWaitsForACode(t *testing.T) {
	f := newFixture(t)
	r := newResend(f)
	question := r.onItsWay(f.admin("مشرف تجريبي"), "[نص رد الشيخ]")
	r.codes(1, "resend", "QUEUED", f.now)
	if n := r.deliver(); n != 0 {
		t.Error("the answer went before a code")
	}
	r.want(question.ID, "waiting, 0 failed, in 0s")
	f.replica(`DELETE FROM transactional_email_deliveries`)
	// A code that has to wait, and one of a provider that is not used any more.
	r.codes(1, "resend", "QUEUED", f.now.Add(time.Minute))
	r.codes(1, "mailpit", "QUEUED", f.now)
	r.deliver()
	r.want(question.ID, "sent, 0 failed")
}

// FR-026: when the service says that the day is over, it is asked once.
func TestTheServiceSaysThatTheDayIsOver(t *testing.T) {
	for _, name := range []string{"daily_quota_exceeded", "monthly_quota_exceeded"} {
		f := newFixture(t)
		r := newResend(f)
		admin := f.admin("مشرف تجريبي")
		var asked []string
		for range 10 {
			asked = append(asked, r.onItsWay(admin, "[نص رد الشيخ]").Code)
		}
		r.says = func(call int) (*http.Response, error) {
			if call > 3 {
				return refusal(http.StatusTooManyRequests, name), nil
			}
			return nil, nil
		}
		r.deliver()
		f.now = f.now.Add(6 * time.Hour)
		r.deliver()
		if r.calls != 4 || !slices.Equal(r.subjects(), asked[:3]) {
			t.Errorf("%s: %d calls, %d arrived", name, r.calls, len(r.arrived))
		}
		if n := f.count(`SELECT count(*) FROM answer_deliveries WHERE status = 'waiting' AND reason = 'daily_limit' AND attempts = 0`); n != 7 {
			t.Errorf("%s: %d wait for tomorrow", name, n)
		}
		if n := f.count(`SELECT count(*) FROM service_checks WHERE name = 'email' AND NOT ok AND detail = '{"paused_until": "2026-12-26T00:05:00Z"}'`); n != 1 {
			t.Errorf("%s: the pause is not written down", name)
		}
		r.says = nil
		f.now = time.Date(2026, 12, 26, 0, 4, 59, 0, time.UTC)
		if n := r.deliver(); n != 0 {
			t.Errorf("%s: %d went out before the pause was over", name, n)
		}
		f.now = f.now.Add(time.Second)
		r.deliver()
		if !slices.Equal(r.subjects(), asked) {
			t.Errorf("%s: %d arrived on the next day, or in another order", name, len(r.arrived))
		}
		if n := f.count(`SELECT count(*) FROM service_checks WHERE name = 'email' AND ok AND detail = '{}'`); n != 1 {
			t.Errorf("%s: the pause did not end", name)
		}
	}
}
