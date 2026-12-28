// Package ratelimit makes privacy-safe admission decisions against versioned,
// layered policies. Its state is disposable; callers never use it as business
// or authorization authority.
package ratelimit

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

type Dimension string

const (
	DimensionEndpoint   Dimension = "endpoint"
	DimensionIdentifier Dimension = "identifier"
	DimensionNetwork    Dimension = "network"
	DimensionSourceAddr Dimension = "source_address"
	DimensionAnonymous  Dimension = "anonymous"
	DimensionGlobal     Dimension = "global"
)

var policyIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*-v[1-9][0-9]*$`)

type Rule struct {
	Dimension  Dimension
	Limit      int64
	LocalLimit int64
	Burst      int64
}

// Policy is an immutable-by-convention quota definition assembled at startup.
// LocalLimit must never exceed its distributed counterpart.
type Policy struct {
	ID           string
	Category     string
	Endpoint     string
	Window       time.Duration
	Rules        []Rule
	LocalMaxKeys int
	FailClosed   bool
}

func (p Policy) Validate() error {
	if !policyIDPattern.MatchString(p.ID) {
		return errors.New("rate-limit policy ID must be explicitly versioned")
	}
	if p.Category == "" || p.Endpoint == "" {
		return errors.New("rate-limit policy category and endpoint are required")
	}
	if p.Window < time.Millisecond {
		return errors.New("rate-limit policy window must be at least one millisecond")
	}
	if len(p.Rules) == 0 {
		return errors.New("rate-limit policy must define at least one dimension")
	}
	if p.LocalMaxKeys <= 0 {
		return errors.New("strict local fallback must have a positive key bound")
	}
	seen := make(map[Dimension]struct{}, len(p.Rules))
	for _, rule := range p.Rules {
		switch rule.Dimension {
		case DimensionEndpoint, DimensionIdentifier, DimensionNetwork, DimensionSourceAddr,
			DimensionAnonymous, DimensionGlobal:
		default:
			return fmt.Errorf("unsupported rate-limit dimension %q", rule.Dimension)
		}
		if _, duplicate := seen[rule.Dimension]; duplicate {
			return fmt.Errorf("duplicate rate-limit dimension %q", rule.Dimension)
		}
		seen[rule.Dimension] = struct{}{}
		if rule.Limit <= 0 || rule.LocalLimit <= 0 || rule.LocalLimit > rule.Limit {
			return fmt.Errorf("unsafe limits for rate-limit dimension %q", rule.Dimension)
		}
		if rule.Burst < 0 {
			return fmt.Errorf("invalid burst for rate-limit dimension %q", rule.Dimension)
		}
	}
	return nil
}

const (
	ProtectedLearningProgressSourceRequestsPerMinute int64 = 1200
	ProtectedLearningProgressSourceBurst             int64 = 120
)

func ProtectedLearningProgressSourcePolicy() Policy {
	return Policy{
		ID:       "learning-progress-source-v1",
		Category: "PROTECTED_LEARNING",
		Endpoint: "learning-progress-source",
		Window:   time.Minute,
		Rules: []Rule{{
			Dimension: DimensionSourceAddr, Limit: ProtectedLearningProgressSourceRequestsPerMinute,
			LocalLimit: ProtectedLearningProgressSourceRequestsPerMinute, Burst: ProtectedLearningProgressSourceBurst,
		}},
		LocalMaxKeys: 8192,
		FailClosed:   true,
	}
}

// AdmissionPolicy limits sign-up, the requests for a code and for a password
// reset, and the use of a code. The numbers fit one small site and are the same
// everywhere (spec 009, research R6, Q16).
func AdmissionPolicy(endpoint string) Policy {
	return Policy{
		ID:       endpoint + "-v1",
		Category: "PUBLIC_IDENTITY",
		Endpoint: endpoint,
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: 60, LocalLimit: 6},
			{Dimension: DimensionIdentifier, Limit: 6, LocalLimit: 2},
			{Dimension: DimensionNetwork, Limit: 30, LocalLimit: 4},
			{Dimension: DimensionAnonymous, Limit: 10, LocalLimit: 2},
			{Dimension: DimensionGlobal, Limit: 300, LocalLimit: 20},
		},
		LocalMaxKeys: 4096,
	}
}

// QuestionPolicy has the numbers of AdmissionPolicy for the form «اسأل الشيخ»,
// without the one for the address in it: the day's limit of that address is
// counted exactly in PostgreSQL, so nothing made from it has to go into Redis
// (spec 006, research R1 and R2).
func QuestionPolicy() Policy {
	return Policy{
		ID:       "questions-v1",
		Category: "PUBLIC_SITE",
		Endpoint: "questions",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: 60, LocalLimit: 6},
			{Dimension: DimensionNetwork, Limit: 30, LocalLimit: 4},
			{Dimension: DimensionAnonymous, Limit: 10, LocalLimit: 2},
			{Dimension: DimensionGlobal, Limit: 300, LocalLimit: 20},
		},
		LocalMaxKeys: 4096,
	}
}

// SimilarQuestionsPolicy limits what is looked for while somebody types a
// question (spec 006, contracts/http-api.md). The page asks after a pause.
func SimilarQuestionsPolicy() Policy {
	return Policy{
		ID:       "similar-questions-v1",
		Category: "PUBLIC_SITE",
		Endpoint: "similar-questions",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionSourceAddr, Limit: 30, LocalLimit: 30},
		},
		LocalMaxKeys: 8192,
	}
}

// PlaysPolicy limits how often lessons are counted as played (spec 006, BR-D3): it
// is against a page that is stuck, and a number that is lost harms nobody.
func PlaysPolicy() Policy {
	return Policy{
		ID:       "plays-v1",
		Category: "PUBLIC_SITE",
		Endpoint: "plays",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionSourceAddr, Limit: 30, LocalLimit: 30},
		},
		LocalMaxKeys: 8192,
	}
}

// QuestionTrackPolicy limits what is asked with a private link (spec 006,
// contracts/http-api.md). A page that waits for the bot asks twelve times a
// minute, and several people can share an address.
func QuestionTrackPolicy() Policy {
	return Policy{
		ID:       "question-track-v1",
		Category: "PUBLIC_SITE",
		Endpoint: "question-track",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionSourceAddr, Limit: 60, LocalLimit: 60, Burst: 20},
		},
		LocalMaxKeys: 8192,
	}
}

// StudentPurchaseRequestsPolicy meters the authenticated purchase route.
//
// It is a separate policy from PurchaseRequestsPolicy because that one budgets
// an *anonymous browser*: its dimensions include the anonymous-session
// identifier, which an authenticated request does not carry. Reusing it on this
// route made every call fail closed — the limiter could not evaluate a
// dimension the request had no value for, and a fail-closed policy answers
// UNAVAILABLE rather than guessing.
//
// The dimensions here are the ones an authenticated request actually has. The
// identifier is the Account, which is stronger than the claimed address the
// public route had to key on: it cannot be varied by spelling, and it is the
// thing the operational budget — the Admin sales queue — is really protecting.
// It stays fail-closed for the same reason its predecessor did: an unmetered
// route into that queue is worse than a refused one.
func StudentPurchaseRequestsPolicy() Policy {
	return Policy{
		ID:       "me-purchase-requests-v1",
		Category: "STUDENT_PURCHASE",
		Endpoint: "me-purchase-requests",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: 60, LocalLimit: 6},
			{Dimension: DimensionIdentifier, Limit: 6, LocalLimit: 2},
			{Dimension: DimensionSourceAddr, Limit: 20, LocalLimit: 3},
			{Dimension: DimensionGlobal, Limit: 300, LocalLimit: 20},
		},
		LocalMaxKeys: 4096,
		FailClosed:   true,
	}
}

func DevelopmentAnonymousBootstrapPolicy() Policy {
	return Policy{
		ID:       "anonymous-session-bootstrap-v1",
		Category: "PUBLIC_IDENTITY_CAPABILITY",
		Endpoint: "session-bootstrap",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: 120, LocalLimit: 12},
			{Dimension: DimensionNetwork, Limit: 60, LocalLimit: 8},
			{Dimension: DimensionGlobal, Limit: 600, LocalLimit: 30},
		},
		LocalMaxKeys: 4096,
	}
}

const (
	ProductionSessionBootstrapRequestsPerMinute int64 = 600
	ProductionLoginIdentifierAttemptsPerMinute  int64 = 6
	ProductionLoginAnonymousAttemptsPerMinute   int64 = 10
	ProductionLoginSourceAttemptsPerMinute      int64 = 30
	ProductionLoginSharedAttemptsPerMinute      int64 = 600

	HumanChecksPerSourcePerMinute  int64 = 30
	HumanChecksPerBrowserPerMinute int64 = 10
)

// HumanCheckPolicy limits how often one address and one browser can make the
// API ask Turnstile (spec 009, FR-015). It comes before the limits of the
// route: those count tries for one account, and a program that never passes the
// check must not be able to use them up. Without Redis the numbers hold in each
// process.
func HumanCheckPolicy() Policy {
	return Policy{
		ID:       "human-check-v1",
		Category: "PUBLIC_IDENTITY",
		Endpoint: "human-check",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionSourceAddr, Limit: HumanChecksPerSourcePerMinute, LocalLimit: HumanChecksPerSourcePerMinute},
			{Dimension: DimensionAnonymous, Limit: HumanChecksPerBrowserPerMinute, LocalLimit: HumanChecksPerBrowserPerMinute},
		},
		LocalMaxKeys: 8192,
	}
}

// ProductionAnonymousBootstrapPolicy admits the cheap browser bootstrap that
// must precede login. It performs no database lookup or password verification,
// and its exact-source ceiling accommodates the approved 500-Student campus-NAT
// burst without trusting a client-supplied forwarding header.
func ProductionAnonymousBootstrapPolicy() Policy {
	return Policy{
		ID:       "anonymous-session-bootstrap-v2",
		Category: "PUBLIC_IDENTITY_CAPABILITY",
		Endpoint: "session-bootstrap",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: ProductionSessionBootstrapRequestsPerMinute, LocalLimit: ProductionSessionBootstrapRequestsPerMinute},
			{Dimension: DimensionSourceAddr, Limit: ProductionSessionBootstrapRequestsPerMinute, LocalLimit: ProductionSessionBootstrapRequestsPerMinute},
			{Dimension: DimensionGlobal, Limit: ProductionSessionBootstrapRequestsPerMinute, LocalLimit: ProductionSessionBootstrapRequestsPerMinute},
		},
		LocalMaxKeys: 8192,
	}
}

// PasswordResetCompletionPolicy bounds the unauthenticated reset
// completion endpoint far more tightly than the generic admission policy.
//
// Completion is the only anonymous route that can reach Argon2id, so it is the
// cheapest request an attacker can send for the most server CPU. The generic
// policy is a poor fit for it: its identifier dimension keys on the presented
// token, and an attacker varies that freely, so that dimension contributes no
// protection at all against random-token flooding. The limits that actually
// bind here are network, endpoint, and global, and they are set well below the
// admission defaults.
//
// A service-side preflight rejects unknown tokens before any hashing, so these
// limits are the second line rather than the only one.
func PasswordResetCompletionPolicy() Policy {
	return Policy{
		ID:       "password-resets-v1",
		Category: "PUBLIC_IDENTITY_CREDENTIAL",
		Endpoint: "password-resets",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: 20, LocalLimit: 3},
			{Dimension: DimensionIdentifier, Limit: 5, LocalLimit: 2},
			{Dimension: DimensionNetwork, Limit: 10, LocalLimit: 2},
			{Dimension: DimensionAnonymous, Limit: 5, LocalLimit: 2},
			{Dimension: DimensionGlobal, Limit: 60, LocalLimit: 8},
		},
		LocalMaxKeys: 4096,
	}
}

// SessionPolicy limits the traffic of signed-in accounts. The identifier input
// is already a one-way digest of the presented opaque authority and is
// HMAC-keyed again by the limiter. The numbers are the same everywhere.
func SessionPolicy(endpoint string) Policy {
	return Policy{
		ID:       endpoint + "-v1",
		Category: "AUTHENTICATED_SESSION",
		Endpoint: endpoint,
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: 120, LocalLimit: 12},
			{Dimension: DimensionIdentifier, Limit: 30, LocalLimit: 4},
			{Dimension: DimensionNetwork, Limit: 60, LocalLimit: 8},
			{Dimension: DimensionGlobal, Limit: 600, LocalLimit: 30},
		},
		LocalMaxKeys: 4096,
	}
}

// SessionReadPolicy limits who is signed in and where. A page that is loaded asks
// the first to get its form token, so 200 students of one exam must not use it up
// for each other, also behind one address. Without Redis each process counts with
// the same numbers (spec 007, research R18). SessionPolicy keeps the rest, which
// is one press of one person.
func SessionReadPolicy(endpoint string) Policy {
	return Policy{
		ID:       endpoint + "-v2",
		Category: "AUTHENTICATED_SESSION",
		Endpoint: endpoint,
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: 12_000, LocalLimit: 12_000},
			{Dimension: DimensionIdentifier, Limit: 30, LocalLimit: 30},
			{Dimension: DimensionNetwork, Limit: 3_000, LocalLimit: 3_000},
			{Dimension: DimensionGlobal, Limit: 12_000, LocalLimit: 12_000},
		},
		LocalMaxKeys: 4096,
	}
}

// SessionConfirmationPolicy limits the password that somebody signed in types
// again. It has the numbers of ProductionLoginPolicy, with the account in the
// place of the address: this is a second place to guess a password.
func SessionConfirmationPolicy() Policy {
	return Policy{
		ID:       "session-confirmations-v1",
		Category: "AUTHENTICATED_SESSION",
		Endpoint: "session-confirmations",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: ProductionLoginSharedAttemptsPerMinute, LocalLimit: ProductionLoginSharedAttemptsPerMinute},
			{Dimension: DimensionIdentifier, Limit: ProductionLoginIdentifierAttemptsPerMinute, LocalLimit: ProductionLoginIdentifierAttemptsPerMinute},
			{Dimension: DimensionSourceAddr, Limit: ProductionLoginSourceAttemptsPerMinute, LocalLimit: ProductionLoginSourceAttemptsPerMinute},
			{Dimension: DimensionGlobal, Limit: ProductionLoginSharedAttemptsPerMinute, LocalLimit: ProductionLoginSharedAttemptsPerMinute},
		},
		LocalMaxKeys: 8192,
		FailClosed:   true,
	}
}

// The numbers of the routes under /me (spec 007, research R18).
const (
	StudentRequestsPerMinute  int64 = 120
	ListeningChangesPerMinute int64 = 12
	AttemptAnswersPerMinute   int64 = 120
	AttemptPagesPerMinute     int64 = 20
)

// StudentPolicy limits a route under /me for one account or one attempt, and for
// nothing else: a number for the site or for a network would let the students of
// one exam refuse each other while their time runs.
func StudentPolicy(endpoint string, limit int64) Policy {
	return Policy{
		ID:           endpoint + "-v1",
		Category:     "STUDENT",
		Endpoint:     endpoint,
		Window:       time.Minute,
		Rules:        []Rule{{Dimension: DimensionIdentifier, Limit: limit, LocalLimit: limit}},
		LocalMaxKeys: 4096,
	}
}

// DevelopmentLoginPolicy adds the anonymous-browser layer to the keyed
// normalized-email, network, endpoint, and global layers.
func DevelopmentLoginPolicy() Policy {
	return Policy{
		ID:       "sessions-v1",
		Category: "PUBLIC_AUTHENTICATION",
		Endpoint: "sessions",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: 60, LocalLimit: 6},
			{Dimension: DimensionIdentifier, Limit: 6, LocalLimit: 2},
			{Dimension: DimensionNetwork, Limit: 30, LocalLimit: 4},
			{Dimension: DimensionAnonymous, Limit: 10, LocalLimit: 2},
			{Dimension: DimensionGlobal, Limit: 300, LocalLimit: 20},
		},
		LocalMaxKeys: 4096,
	}
}

// ProductionLoginPolicy bounds the tries for one email address, from one browser
// and from one address. The ceiling for everyone together is far above them, so
// that nobody can close sign-in for the others. Redis is authoritative because
// that ceiling protects the expensive password verification across processes.
//
// v2 let one address try 600 times a minute, for the campuses of another site.
func ProductionLoginPolicy() Policy {
	return Policy{
		ID:       "sessions-v3",
		Category: "PUBLIC_AUTHENTICATION",
		Endpoint: "sessions",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: ProductionLoginSharedAttemptsPerMinute, LocalLimit: ProductionLoginSharedAttemptsPerMinute},
			{Dimension: DimensionIdentifier, Limit: ProductionLoginIdentifierAttemptsPerMinute, LocalLimit: ProductionLoginIdentifierAttemptsPerMinute},
			{Dimension: DimensionSourceAddr, Limit: ProductionLoginSourceAttemptsPerMinute, LocalLimit: ProductionLoginSourceAttemptsPerMinute},
			{Dimension: DimensionAnonymous, Limit: ProductionLoginAnonymousAttemptsPerMinute, LocalLimit: ProductionLoginAnonymousAttemptsPerMinute},
			{Dimension: DimensionGlobal, Limit: ProductionLoginSharedAttemptsPerMinute, LocalLimit: ProductionLoginSharedAttemptsPerMinute},
		},
		LocalMaxKeys: 8192,
		FailClosed:   true,
	}
}

// ProtectedLearningReportsPerHour is FR-032's report-submission ceiling. It is
// deliberately separate from the duplicate constraint, which is a database
// index: a limit alone permits five identical reports about one Lesson, and a
// constraint alone permits five hundred about five hundred Lessons (R-11).
const ProtectedLearningReportsPerHour int64 = 5

// ProtectedLearningReportPolicy bounds one Student's report submissions to
// five per hour, keyed on the authenticated Account alone.
//
// The Account is the whole key on purpose. Adding the Course or the report
// target would let one Student open a fresh quota per Course, which is the
// abuse this limit exists to bound; adding the session would let the same
// Student reset the quota by logging in again. Neither the request body nor
// the encrypted report context contributes anything to the key — the context
// is not even decrypted before this decision runs.
//
// The local fallback carries the identical limit, so a Redis outage narrows
// the quota's scope to one process but never widens it.
func ProtectedLearningReportPolicy() Policy {
	return Policy{
		ID:       "learning-report-v1",
		Category: "PROTECTED_LEARNING",
		Endpoint: "learning-report",
		Window:   time.Hour,
		Rules: []Rule{
			{Dimension: DimensionIdentifier, Limit: ProtectedLearningReportsPerHour, LocalLimit: ProtectedLearningReportsPerHour},
		},
		LocalMaxKeys: 8192,
	}
}

const (
	// ProtectedLearningPlaybackIssuancesPer10Min is FR-017's Student ceiling, sized
	// by R-04: an issuance is per playback *session*, not per segment, so 30 in ten
	// minutes accommodates heavy Lesson-hopping while sustained excess is scripted
	// extraction rather than study.
	ProtectedLearningPlaybackIssuancesPer10Min int64 = 30
	// ProtectedLearningPlaybackSourceIssuancesPer10Min is the separate per-source
	// ceiling FR-017 and BR-102 require. R-04 mandates that a source ceiling exist
	// but fixes no number, so this one is chosen and recorded in D-071.
	//
	// 600 is twenty times one Student's full quota, so no single ordinary Student can
	// exhaust it — the property that keeps a shared campus NAT usable. It still
	// supports roughly 100 concurrent learners behind one address at a heavy six
	// issuances per ten minutes each, consistent with the population D-061 sized the
	// Progress source ceiling against, while capping sustained scripted extraction at
	// one issuance per second from any single network source.
	ProtectedLearningPlaybackSourceIssuancesPer10Min int64 = 600
	// playbackIssuanceWindow is R-04's ten-minute window, shared by both dimensions
	// so the two ceilings are comparable.
	playbackIssuanceWindow = 10 * time.Minute
)

// PublicPreviewPolicy budgets anonymous signing by the trusted source address
// before any storage URL is issued. The Course or Asset identifier is never a
// limiter key: public-media existence must not affect a caller's quota and
// cannot become an inventory oracle.
func PublicPreviewPolicy() Policy {
	return Policy{
		ID:       "public-preview-v1",
		Category: "PUBLIC_MEDIA",
		Endpoint: "public-preview",
		Window:   playbackIssuanceWindow,
		Rules: []Rule{
			{Dimension: DimensionEndpoint, Limit: 1200, LocalLimit: 1200},
			{Dimension: DimensionSourceAddr, Limit: 120, LocalLimit: 120},
			{Dimension: DimensionGlobal, Limit: 12000, LocalLimit: 12000},
		},
		LocalMaxKeys: 8192,
		FailClosed:   true,
	}
}

// PublicSearchPolicy limits search per visitor's address (spec 003, FR-027,
// research R7). A mobile network puts many people behind one address, so it is
// generous: twenty searches at once, then one a second. Search goes on without
// Redis, under the same numbers in every process.
func PublicSearchPolicy() Policy {
	return Policy{
		ID:       "public-search-v1",
		Category: "PUBLIC_SITE",
		Endpoint: "search",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionSourceAddr, Limit: 60, LocalLimit: 60, Burst: 20},
		},
		LocalMaxKeys: 8192,
	}
}

// AdminYouTubePolicy limits what one admin asks of YouTube: previews, imports,
// syncs and confirmations together (spec 004, contracts/http-api.md). One
// playlist may cost forty units of the day's budget.
func AdminYouTubePolicy() Policy {
	return Policy{
		ID:       "admin-youtube-v1",
		Category: "ADMIN",
		Endpoint: "admin-youtube",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionIdentifier, Limit: 20, LocalLimit: 20},
		},
		LocalMaxKeys: 1024,
	}
}

// AdminVideoCheckPolicy limits the check of a link while an admin types it
// (spec 004, FR-019). It costs one unit, and has a limit of its own so that
// typing never stops an import.
func AdminVideoCheckPolicy() Policy {
	return Policy{
		ID:       "admin-video-check-v1",
		Category: "ADMIN",
		Endpoint: "admin-video-check",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionIdentifier, Limit: 60, LocalLimit: 60},
		},
		LocalMaxKeys: 1024,
	}
}

// ProtectedLearningProgressPolicy limits one Student's writes for one stable
// Lesson. The key is assembled only from authenticated server state, never
// from a request body.
func ProtectedLearningProgressPolicy() Policy {
	return Policy{
		ID:       "learning-progress-v1",
		Category: "PROTECTED_LEARNING",
		Endpoint: "learning-progress",
		Window:   time.Minute,
		Rules: []Rule{
			{Dimension: DimensionIdentifier, Limit: 12, LocalLimit: 12},
		},
		LocalMaxKeys: 8192,
	}
}
