// Package problem implements the RFC 9457 Problem Details envelope frozen in
// design §2.3.
//
// It is the only error shape /api/v1 returns. The package deliberately does
// not depend on the web framework so that handlers, middleware, and recovery
// all write the identical representation.
package problem

import (
	"encoding/json"
	"net/http"
	"time"
)

// ContentType is the media type every error response carries.
const ContentType = "application/problem+json"

// typeBase prefixes the Alshimy-controlled absolute `type` URIs that are the
// canonical machine identifier for a problem.
const typeBase = "https://api.alshimy.com/problems/"

// Location values for a validation violation that is not in the body.
const (
	LocationBody   = "body"
	LocationQuery  = "query"
	LocationPath   = "path"
	LocationHeader = "header"
	LocationCookie = "cookie"
)

// Violation is one field-level validation failure. It carries only a safe
// code, safe guidance, and the location of the offending input — never the
// value the client sent, which may be a credential.
type Violation struct {
	Code      string `json:"code"`
	Detail    string `json:"detail,omitempty"`
	Location  string `json:"location,omitempty"`
	Pointer   string `json:"pointer,omitempty"`
	Parameter string `json:"parameter,omitempty"`
}

// Problem is the response body. Field order follows §2.3's example.
//
// Nothing here may carry a stack trace, SQL or constraint text, storage object
// key, provider payload, internal address, or another Account's state. Callers
// construct Detail from fixed safe strings, not from a wrapped error.
type Problem struct {
	Type       string      `json:"type"`
	Title      string      `json:"title"`
	Status     int         `json:"status"`
	Detail     string      `json:"detail,omitempty"`
	Instance   string      `json:"instance,omitempty"`
	Code       string      `json:"code"`
	RequestID  string      `json:"request_id,omitempty"`
	Violations []Violation `json:"errors,omitempty"`
	// UsageCount says how many records still use what IN_USE refused to delete.
	UsageCount int `json:"usage_count,omitempty"`
	// SeriesID names the series that PLAYLIST_ALREADY_IMPORTED found.
	SeriesID string `json:"series_id,omitempty"`
	// Count is how many videos PLAYLIST_TOO_LONG counted.
	Count int `json:"count,omitempty"`
	// Current is the manual stream that LIVE_ALREADY_ON found on, as the live
	// screen shows it to every admin.
	Current any `json:"current,omitempty"`
	// Message is what the admins wrote for visitors while INTAKE_CLOSED.
	Message string `json:"message,omitempty"`
	// Limit is how many questions QUESTION_LIMIT_EMAIL allows in a day.
	Limit int `json:"limit,omitempty"`
	// Missing is everything that EXAM_INCOMPLETE still asks for, with its question.
	Missing any `json:"missing,omitempty"`
	// ResumeAt is when EMAIL_DAY_FULL ends.
	ResumeAt *time.Time `json:"resume_at,omitempty"`
	// EndsAt is when the attempt of STILL_RUNNING ends.
	EndsAt *time.Time `json:"ends_at,omitempty"`
	// Findings are the places of PERSONAL_DETAILS_FOUND.
	Findings any `json:"findings,omitempty"`
}

// New builds a problem whose `type` URI and uppercase `code` are generated
// from each other, so the two can never contradict as §2.3 requires.
//
// slug is the kebab-case identifier, e.g. "validation-failed", which yields
// type ".../problems/validation-failed" and code "VALIDATION_FAILED".
func New(status int, slug, title, detail string) Problem {
	return Problem{
		Type:   typeBase + slug,
		Title:  title,
		Status: status,
		Detail: detail,
		Code:   codeFromSlug(slug),
	}
}

// The constructors below are the closed set of problem classes the API may
// return. Handlers choose among them; they never build a Problem from an
// internal error's text, because that text carries bucket and object keys,
// filesystem paths, queue names, database constraint names, and raw provider
// messages.

// Malformed reports a structurally invalid request — unparseable JSON, a wrong
// JSON type, a body that is not what the media type promised. It deliberately
// carries no parser detail: a decoder message quotes the offending input.
func Malformed() Problem {
	return New(http.StatusBadRequest, "malformed-json",
		"Malformed JSON",
		"The JSON request body could not be parsed.")
}

// ContentTooLarge reports that the request body crossed the endpoint's fixed
// byte limit. The configured limit is deliberately not reflected to callers.
func ContentTooLarge() Problem {
	return New(http.StatusRequestEntityTooLarge, "content-too-large",
		"Request content too large",
		"The request body is too large.")
}

// UnsupportedMediaType reports a request body that is not UTF-8 JSON.
func UnsupportedMediaType() Problem {
	return New(http.StatusUnsupportedMediaType, "unsupported-media-type",
		"Unsupported media type",
		"The request body must be UTF-8 JSON.")
}

func NotAcceptable() Problem {
	return New(http.StatusNotAcceptable, "not-acceptable",
		"Unsupported response representation",
		"The requested response language or representation is not available.")
}

// ValidationFailed reports a syntactically valid request whose field values are
// semantically unacceptable. Attach Violations to say which.
func ValidationFailed() Problem {
	return New(http.StatusUnprocessableEntity, "validation-failed",
		"Request validation failed",
		"One or more fields are invalid.")
}

// TokenInvalid deliberately collapses every unusable action-secret state.
// Unknown, malformed, wrong-purpose, expired, consumed, and superseded values
// must not become an oracle for Account or token lifecycle state (BR-008).
func TokenInvalid() Problem {
	return New(http.StatusBadRequest, "token-invalid",
		"Link unavailable",
		"This verification link cannot be used.")
}

// CSRFValidationFailed covers both an unusable anonymous synchronizer token
// and an untrusted Origin/Referer. The response does not say which check
// failed, so it cannot help a caller tune a cross-site request.
func CSRFValidationFailed() Problem {
	return New(http.StatusForbidden, "csrf-validation-failed",
		"Request validation failed",
		"The request could not be accepted from this browser context.")
}

// HumanCheckFailed covers a check that is missing, refused, used, expired, or
// made on another form or site. The response does not say which: that would tell
// the writer of a program what to change.
func HumanCheckFailed() Problem {
	return New(http.StatusForbidden, "human-check-failed",
		"Human check failed",
		"The request could not be accepted. Repeat the check and try again.")
}

// HumanCheckUnavailable means that nobody could say whether the visitor is a
// person. The request is refused all the same (spec 009, FR-014).
func HumanCheckUnavailable() Problem {
	return New(http.StatusServiceUnavailable, "human-check-unavailable",
		"Service temporarily unavailable",
		"This request cannot be accepted right now. Try again shortly.")
}

// RateLimited is returned only after a configured policy was evaluated and
// found exhausted. Infrastructure failure uses RateLimitingUnavailable
// instead; calling both conditions "limited" would fabricate a quota decision.
func RateLimited() Problem {
	return New(http.StatusTooManyRequests, "rate-limited",
		"Too many requests",
		"Please wait before trying again.")
}

// RateLimitingUnavailable means neither Redis nor the policy's bounded local
// fallback could make a safe decision.
func RateLimitingUnavailable() Problem {
	return New(http.StatusServiceUnavailable, "rate-limiting-unavailable",
		"Service temporarily unavailable",
		"This request cannot be accepted right now. Try again shortly.")
}

// RegistrationUnavailable is intentionally generic across missing current
// policy and failed required credential screening. Those are distinct
// protected diagnostics, not public response classes.
func RegistrationUnavailable() Problem {
	return New(http.StatusServiceUnavailable, "registration-unavailable",
		"Registration temporarily unavailable",
		"Registration cannot be completed right now. Try again shortly.")
}

// TransactionalDeliveryUnavailable means the durable source/outbox admission
// boundary is unsafe. It says nothing about Account existence, a provider, or
// whether any message could have been delivered.
func TransactionalDeliveryUnavailable() Problem {
	return New(http.StatusServiceUnavailable, "transactional-delivery-unavailable",
		"Request temporarily unavailable",
		"This request cannot be accepted right now. Try again shortly.")
}

// Unauthenticated reports missing or unusable authentication. Its companion
// WWW-Authenticate challenge is added by the writer.
func Unauthenticated() Problem {
	return New(http.StatusUnauthorized, "authentication-required",
		"Authentication required",
		"This resource requires an authenticated session.")
}

// AuthenticationFailed deliberately collapses every syntactically admissible
// login denial. Unknown email, wrong password, unverified Account, inactive
// Account, and a candidate that changed during admission all share this body.
func AuthenticationFailed() Problem {
	return New(http.StatusUnauthorized, "authentication-failed",
		"Authentication failed",
		"The email or password is incorrect.")
}

// SessionReplaced reports the one tolerated immediate, non-sensitive
// presentation of a superseded session value. It does not disclose generation
// numbers or whether a replacement remains usable.
func SessionReplaced() Problem {
	return New(http.StatusUnauthorized, "session-replaced",
		"Session replaced",
		"This session has been replaced. Sign in again to continue.")
}

// SessionReuseDetected reports confirmed replay after the family has been
// revoked. The same response is used regardless of which generation or
// request class supplied the evidence.
func SessionReuseDetected() Problem {
	return New(http.StatusUnauthorized, "session-reuse-detected",
		"Session unavailable",
		"This session can no longer be used. Sign in again to continue.")
}

// SessionCSRFFailed reports a missing or mismatched authenticated-session CSRF
// value without reflecting the value or explaining how the check failed.
func SessionCSRFFailed() Problem {
	return New(http.StatusForbidden, "csrf-failed",
		"Request validation failed",
		"The request could not be validated for this session.")
}

// OriginNotAllowed is distinct from CSRF failure for clients while still
// withholding the configured trusted origin.
func OriginNotAllowed() Problem {
	return New(http.StatusForbidden, "origin-not-allowed",
		"Browser origin not allowed",
		"This request is not allowed from the current browser origin.")
}

// AuthenticationUnavailable is the fail-closed result when session admission
// or resolution cannot make an authoritative decision.
func AuthenticationUnavailable() Problem {
	return New(http.StatusServiceUnavailable, "authentication-unavailable",
		"Authentication temporarily unavailable",
		"Authentication cannot be completed right now. Try again shortly.")
}

// NotAuthorized reports an authenticated principal without authority here.
//
// The detail is deliberately uniform: §6.1 keeps typed policy reasons —
// NOT_OWNER, ACCESS_NOT_COVERED, RESOURCE_SUSPENDED — for tests and security
// monitoring, and out of public errors, so the response cannot be used to
// probe ownership or coverage.
func NotAuthorized() Problem {
	return New(http.StatusForbidden, "not-authorized",
		"Not authorized",
		"This resource is not available to the current session.")
}

// RecentAuthenticationRequired asks for the password once more: the session is
// good, and what was asked for cannot be undone.
func RecentAuthenticationRequired() Problem {
	return New(http.StatusForbidden, "recent-authentication-required",
		"Confirm the password",
		"This needs a session whose password was typed in the last minutes.")
}

// NotFound reports an absent or concealed resource. §6.1 permits the same 404
// for absence and invisibility, so this body never distinguishes the two.
func NotFound() Problem {
	return New(http.StatusNotFound, "not-found",
		"Resource not found",
		"The requested resource does not exist.")
}

// MethodNotAllowed reports a known path carrying an unsupported method.
func MethodNotAllowed() Problem {
	return New(http.StatusMethodNotAllowed, "method-not-allowed",
		"Method not allowed",
		"The requested method is not supported for this resource.")
}

// StateConflict reports a well-formed, authorized command that conflicts with
// the resource's current state — a concurrent modification, or a resource that
// already exists.
func StateConflict() Problem {
	return New(http.StatusConflict, "state-conflict",
		"Conflicting resource state",
		"The resource changed while this request was in flight. Reload and try again.")
}

// UnsupportedStateTransition reports a command that is not legal from the
// resource's current state, as distinct from a race. The current state itself
// is not disclosed: internal lifecycle values are not part of the public
// contract.
func UnsupportedStateTransition() Problem {
	return New(http.StatusConflict, "unsupported-state-transition",
		"Unsupported state transition",
		"This operation is not available for the resource in its current state.")
}

// EditConflict reports that someone else changed the record after the caller
// read it, so saving would overwrite their change (spec 002, FR-010).
func EditConflict() Problem {
	return New(http.StatusConflict, "edit-conflict",
		"Changed by someone else",
		"The record changed since it was loaded. Reload it and try again.")
}

// InUse refuses deleting a category or item type that count records still use.
func InUse(count int) Problem {
	p := New(http.StatusConflict, "in-use",
		"Still in use",
		"The record is still in use and cannot be deleted.")
	p.UsageCount = count
	return p
}

// AdminLimit refuses a fifth entry on the admins list (BR-A6).
func AdminLimit() Problem {
	return New(http.StatusConflict, "admin-limit",
		"The admins list is full",
		"The site has at most four admins. Remove one before adding another.")
}

// CannotRemoveSelf refuses an admin who removes their own entry (BR-A6).
func CannotRemoveSelf() Problem {
	return New(http.StatusConflict, "cannot-remove-self",
		"You cannot remove yourself",
		"Another admin has to remove you from the list.")
}

// LastAdmin refuses removing the only active admin (BR-A6).
func LastAdmin() Problem {
	return New(http.StatusConflict, "last-admin",
		"The last admin stays",
		"The site needs at least one active admin.")
}

// NameLocked refuses a student's new name after the first request for an award
// (BR-A3).
func NameLocked() Problem {
	return New(http.StatusConflict, "name-locked",
		"The name is locked",
		"Only an admin can change this name now.")
}

// TelegramOff refuses to connect a chat while the site has no bot (spec 007).
func TelegramOff() Problem {
	return New(http.StatusConflict, "telegram-off",
		"There is no bot",
		"Results are not sent to Telegram at the moment.")
}

// IntakeClosed refuses a question while no new ones are taken (BR-Q6).
func IntakeClosed(message string) Problem {
	p := New(http.StatusConflict, "intake-closed",
		"No new questions now",
		"Questions are not being accepted at the moment.")
	p.Message = message
	return p
}

// QuestionLimitEmail refuses a question after the day's last one from one
// address (BR-Q4).
func QuestionLimitEmail(limit int) Problem {
	p := New(http.StatusConflict, "question-limit-email",
		"The day's questions are used up",
		"No more questions are accepted from this email address today.")
	p.Limit = limit
	return p
}

// QuestionLimitNetwork is the same for one network, which many people can share.
func QuestionLimitNetwork() Problem {
	return New(http.StatusConflict, "question-limit-network",
		"Too many questions from this network",
		"No more questions are accepted from this network today.")
}

// RequestIDReused refuses other content under the id of a stored question.
func RequestIDReused() Problem {
	return New(http.StatusConflict, "request-id-reused",
		"The request id was used",
		"This request id belongs to another submission.")
}

// AnswerEmpty refuses an answer without text, recording and lesson (BR-N2).
func AnswerEmpty() Problem {
	return New(http.StatusUnprocessableEntity, "answer-empty",
		"The answer is empty",
		"An answer needs a text, a recording or a lesson.")
}

// PrivateStaysPrivate refuses to open an answer for everybody that was sent to
// its asker alone (BR-N4).
func PrivateStaysPrivate() Problem {
	return New(http.StatusUnprocessableEntity, "private-stays-private",
		"A private answer stays private",
		"This answer was sent to its asker alone and cannot be published.")
}

// AnswerIsPrivate refuses to publish an answer that was sent to its asker alone
// (BR-N4).
func AnswerIsPrivate() Problem {
	return New(http.StatusUnprocessableEntity, "answer-is-private",
		"The answer is private",
		"Only an answer that was sent as publishable can be published.")
}

// NotReviewed refuses to publish before an admin said that nothing in it shows who
// asked.
func NotReviewed() Problem {
	return New(http.StatusUnprocessableEntity, "not-reviewed",
		"Nobody looked through it",
		"Publishing needs the confirmation that nothing says who asked.")
}

// PersonalDetailsFound lists the places that may say who asked. Only the admin who
// publishes gets them.
func PersonalDetailsFound(findings any) Problem {
	p := New(http.StatusUnprocessableEntity, "personal-details-found",
		"Something may say who asked",
		"Take these places out, or confirm that they can stay.")
	p.Findings = findings
	return p
}

// NoPlayableMedia refuses a published lesson or item with neither a video nor
// an audio file (BR-C3).
func NoPlayableMedia() Problem {
	return New(http.StatusUnprocessableEntity, "no-playable-media",
		"Nothing to play",
		"A published lesson or item needs a video or an audio file.")
}

// SeriesDeleted refuses restoring a lesson while its series is deleted.
func SeriesDeleted() Problem {
	return New(http.StatusConflict, "series-deleted",
		"Series is deleted",
		"Restore the series before restoring this lesson.")
}

// PlaylistNotAvailable answers for a playlist that YouTube does not show. It
// does not say whether the playlist is private or not there (spec 004).
func PlaylistNotAvailable() Problem {
	return New(http.StatusUnprocessableEntity, "playlist-not-available",
		"The playlist is not available",
		"The playlist is private or does not exist.")
}

// PlaylistEmpty refuses importing a playlist without one usable video.
func PlaylistEmpty() Problem {
	return New(http.StatusUnprocessableEntity, "playlist-empty",
		"Nothing to import",
		"The playlist has no video that can become a lesson.")
}

// PlaylistTooLong refuses a playlist of more videos than the site takes.
func PlaylistTooLong(count int) Problem {
	p := New(http.StatusUnprocessableEntity, "playlist-too-long",
		"The playlist is too long",
		"The playlist has more videos than one series takes.")
	p.Count = count
	return p
}

// PlaylistAlreadyImported refuses a second series for one playlist (BR-Y1).
func PlaylistAlreadyImported(seriesID string) Problem {
	p := New(http.StatusConflict, "playlist-already-imported",
		"The playlist is already a series",
		"Another series was imported from this playlist.")
	p.SeriesID = seriesID
	return p
}

// SyncRunning refuses a second sync of a series at the same time.
func SyncRunning() Problem {
	return New(http.StatusConflict, "sync-running",
		"The series is being synced",
		"This series is being compared with its playlist right now. Try again shortly.")
}

// MissingChanged refuses to hide more lessons than the admin confirmed.
func MissingChanged(count int) Problem {
	p := New(http.StatusConflict, "missing-changed",
		"More videos are missing now",
		"More lessons would be hidden than were confirmed.")
	p.Count = count
	return p
}

// LiveAlreadyOn refuses a second manual stream (BR-L3).
func LiveAlreadyOn(current any) Problem {
	p := New(http.StatusConflict, "live-already-on",
		"A stream is on already",
		"Stop the stream that is on before starting another one.")
	p.Current = current
	return p
}

// YouTubeNotConnected reports that the site has no key for YouTube, or one
// that YouTube refuses.
func YouTubeNotConnected() Problem {
	return New(http.StatusServiceUnavailable, "youtube-not-connected",
		"YouTube is not connected",
		"The site has no working connection to YouTube.")
}

// YouTubeLimitReached reports that the day's units are used up. The handler
// says in Retry-After when the next day begins.
func YouTubeLimitReached() Problem {
	return New(http.StatusServiceUnavailable, "youtube-limit-reached",
		"The daily limit is reached",
		"The daily limit of questions to YouTube is reached. Try again tomorrow.")
}

// YouTubeUnavailable reports that YouTube gave no usable answer. Nothing was
// changed.
func YouTubeUnavailable() Problem {
	return New(http.StatusServiceUnavailable, "youtube-unavailable",
		"YouTube did not answer",
		"YouTube gave no answer. Nothing was changed. Try again shortly.")
}

// DependencyUnavailable reports a temporary failure of storage, the queue, or
// a provider. It is separated from Internal so a client can distinguish
// "retry later" from "this will not succeed".
func DependencyUnavailable() Problem {
	return New(http.StatusServiceUnavailable, "dependency-unavailable",
		"Service temporarily unavailable",
		"A dependency is temporarily unavailable. Try again shortly.")
}

// Internal is the generic unexpected-failure problem. Every unhandled fault
// converges here: diagnostics stay in protected logs, correlated only by the
// request ID (§2.3).
func Internal(requestID string) Problem {
	return New(http.StatusInternalServerError, "internal-error",
		"Internal server error",
		"The request could not be completed. If the problem persists, contact support with the request ID.").
		WithRequestID(requestID)
}

// WithRequestID returns a copy carrying the trusted correlation identifier,
// and derives the opaque `instance` URN from it.
//
// `instance` identifies this occurrence and must stay opaque: §2.3 forbids a
// problem from revealing internal structure, so it is not a resource path.
// Deriving it from the request ID keeps a support report, the response header,
// and the protected log correlated by a single value.
func (p Problem) WithRequestID(id string) Problem {
	p.RequestID = id
	if id != "" {
		p.Instance = "urn:alshimy:problem:" + id
	}
	return p
}

// WithViolations returns a copy carrying field-level validation detail.
func (p Problem) WithViolations(v ...Violation) Problem {
	p.Violations = v
	return p
}

// Write emits the problem. It sets the status from Problem.Status so the HTTP
// status line and the body can never disagree — §2.3 makes the status line
// authoritative and requires the body to match it.
//
// Write reports whether it wrote anything. A caller that has already committed
// headers or bytes must not call it; see the recovery middleware, which checks
// before writing rather than appending an invalid second response.
func Write(w http.ResponseWriter, p Problem) error {
	body, err := json.Marshal(p)
	if err != nil {
		// Marshalling a Problem cannot fail for the fixed field set above, but
		// falling through to a bare status is still safer than emitting a
		// half-encoded body.
		w.WriteHeader(http.StatusInternalServerError)
		return err
	}
	w.Header().Set("Content-Type", ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// §2.3 requires the fixed first-party challenge on every browser-facing
	// 401. AlshimySession is an opaque-session challenge, not Basic or Bearer,
	// so it does not prompt the browser for native credentials. The challenge
	// never varies by hidden Account state.
	if p.Status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `AlshimySession realm="alshimy-web"`)
	}

	w.WriteHeader(p.Status)
	_, err = w.Write(body)
	return err
}

// codeFromSlug converts "validation-failed" to "VALIDATION_FAILED".
func codeFromSlug(slug string) string {
	out := make([]byte, 0, len(slug))
	for i := 0; i < len(slug); i++ {
		c := slug[i]
		switch {
		case c == '-':
			out = append(out, '_')
		case c >= 'a' && c <= 'z':
			out = append(out, c-('a'-'A'))
		default:
			out = append(out, c)
		}
	}
	return string(out)
}

// VerificationCodeInvalid collapses every unusable verification-code state for
// exactly the reason TokenInvalid does: wrong digit, unknown challenge,
// expired, superseded, consumed, and "no such pending Account" must all look
// the same, or the response becomes an oracle for which addresses are
// registered and which challenges are live.
//
// It is a separate problem from TokenInvalid only so the screen can say "check
// the code" rather than "check the link" — the two are different recoveries for
// the reader, and neither wording reveals anything.
func VerificationCodeInvalid() Problem {
	return New(http.StatusBadRequest, "verification-code-invalid",
		"Code unavailable",
		"This verification code cannot be used.")
}

// VerificationCodeExhausted is deliberately distinguishable from
// VerificationCodeInvalid. It leaks nothing new — the caller already holds the
// challenge and has already spent its attempts — and withholding it would
// leave the Student retyping a code that can no longer succeed for any value.
func VerificationCodeExhausted() Problem {
	return New(http.StatusTooManyRequests, "verification-code-exhausted",
		"Too many attempts",
		"Request a new verification code to continue.")
}

// VerificationCodeResendTooSoon reports the cooldown. The retry moment is
// already known to the caller from the challenge it holds.
func VerificationCodeResendTooSoon() Problem {
	return New(http.StatusTooManyRequests, "verification-code-resend-too-soon",
		"Code already sent",
		"A verification code was sent recently. Wait before requesting another.")
}

// CodeLimitReached refuses a further code (spec 007, FR-005). It does not say
// whether the address or the network used them up, because the first would tell a
// stranger that somebody else asked for one.
func CodeLimitReached() Problem {
	return New(http.StatusTooManyRequests, "code-limit-reached",
		"No further code for now",
		"Too many codes were requested. Try again later.")
}

// CodeRequestOver refuses a new code for a form that is used, older than 22 hours or
// unknown.
func CodeRequestOver() Problem {
	return New(http.StatusGone, "code-request-over",
		"The request is over",
		"Start again from the form.")
}

// EmailDayFull refuses every form that sends a code while no email can go out.
func EmailDayFull(resumeAt time.Time) Problem {
	p := New(http.StatusServiceUnavailable, "email-day-full",
		"No emails for now",
		"The site cannot send more emails at the moment.")
	at := resumeAt.UTC()
	p.ResumeAt = &at
	return p
}

// Student trusted-device and protected-playback problems.
//
// These are deliberately specific where the rest of the protected surface is
// uniform. The uniform refusal exists to stop a caller learning about Account
// state or Course inventory it has no business knowing; none of that applies
// here, because the caller is an authenticated Student being told something
// about their own Account that they must act on. A generic failure would leave
// them with a video that will not start and no way to find out why.
//
// What they still never disclose is anything about the *other* device: not its
// label, not its platform, not when it started watching, not where it is.

// ExamExists refuses a second exam of a series (BR-E1).
func ExamExists() Problem {
	return New(http.StatusConflict, "exam-exists",
		"The series has an exam",
		"A series has one exam at most.")
}

// ExamHasAttempts refuses deleting an exam that somebody took.
func ExamHasAttempts() Problem {
	return New(http.StatusConflict, "exam-has-attempts",
		"The exam has attempts",
		"Results of students are never deleted with an exam. Close it instead.")
}

// ExamIncomplete refuses publishing and names everything that is missing.
func ExamIncomplete(missing any) Problem {
	p := New(http.StatusUnprocessableEntity, "exam-incomplete",
		"Something is missing",
		"The exam cannot be published before everything in it is there.")
	p.Missing = missing
	return p
}

// ExamClosed refuses a start. It says the same for an exam that is closed, that is
// not published and that never was.
func ExamClosed() Problem {
	return New(http.StatusConflict, "exam-closed",
		"The exam is closed",
		"No attempt can begin at this exam now.")
}

// AwaitingGrading refuses a start while an attempt waits for an admin (BR-E12).
func AwaitingGrading() Problem {
	return New(http.StatusConflict, "awaiting-grading",
		"An attempt waits for grading",
		"The next attempt can begin when the last one has its result.")
}

// AlreadyPassed refuses a start after the exam was passed (BR-E8).
func AlreadyPassed() Problem {
	return New(http.StatusConflict, "already-passed",
		"The exam is passed",
		"Nobody takes an exam again after passing it.")
}

// NoAttemptsLeft refuses a start after the last attempt (BR-E7).
func NoAttemptsLeft() Problem {
	return New(http.StatusConflict, "no-attempts-left",
		"No attempt is left",
		"Every attempt that this exam allows was used.")
}

// NameIncomplete refuses a start without a full name (BR-A2).
func NameIncomplete() Problem {
	return New(http.StatusConflict, "name-incomplete",
		"The full name is missing",
		"An exam needs the full name of its student.")
}

// SignInAgain refuses a start whose session would end while the exam runs.
func SignInAgain() Problem {
	return New(http.StatusConflict, "sign-in-again",
		"The session ends too early",
		"Sign in again: this session would end before the exam does.")
}

// HeldElsewhere tells a page that another one has the attempt now (spec 007, FR-030).
func HeldElsewhere() Problem {
	return New(http.StatusConflict, "held-elsewhere",
		"The attempt is open elsewhere",
		"Another page has this attempt. Nothing of this one was stored.")
}

// AttemptSubmitted tells a page that the attempt has ended.
func AttemptSubmitted() Problem {
	return New(http.StatusConflict, "submitted",
		"The attempt is submitted",
		"No answer is taken any more.")
}

// ChoosePublishing asks what a change of words is: the attempts that are there
// show a correction too, and a new version never.
func ChoosePublishing() Problem {
	return New(http.StatusConflict, "choose-publishing",
		"A correction or a new version",
		"Only words changed, and there are attempts. Say what the change is.")
}

// StillRunning refuses an admin while a student writes: nobody reads along.
func StillRunning(ends time.Time) Problem {
	p := New(http.StatusConflict, "still-running",
		"The attempt runs",
		"An attempt is shown when it is submitted, or when its time is over.")
	at := ends.UTC()
	p.EndsAt = &at
	return p
}

// OwnAttempt refuses an admin who was the student (BR-E11).
func OwnAttempt() Problem {
	return New(http.StatusConflict, "own-attempt",
		"The attempt is your own",
		"Another admin grades it.")
}

// NotAllScored refuses a release while an essay has no points.
func NotAllScored() Problem {
	return New(http.StatusUnprocessableEntity, "not-all-scored",
		"An essay has no points",
		"Give points to every essay first. Nothing is one of them.")
}

// TotalChanged refuses a release of another total than the page announced.
func TotalChanged() Problem {
	return New(http.StatusConflict, "total-changed",
		"The total is another one",
		"The points changed since the page was loaded. Load it again.")
}

// NothingToGrade refuses to take back an attempt without essays.
func NothingToGrade() Problem {
	return New(http.StatusConflict, "nothing-to-grade",
		"The attempt has no essay",
		"The server counted these points, and there is nothing to give.")
}

// AnotherAttemptOpen refuses to take a result back while the student is in another
// attempt, or waits for its result (BR-E12).
func AnotherAttemptOpen() Problem {
	return New(http.StatusConflict, "another-attempt-open",
		"Another attempt is open",
		"This student has another attempt that runs or waits for grading.")
}
