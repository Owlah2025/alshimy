package identity

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

func testPepper(t *testing.T, fill byte) EmailOTPPepper {
	t.Helper()
	pepper, err := NewEmailOTPPepper(config.NewSecret(strings.Repeat(string(fill), 32)))
	if err != nil {
		t.Fatalf("NewEmailOTPPepper: %v", err)
	}
	return pepper
}

// issued makes a code as EmailCodes does.
func issued(t *testing.T, pepper EmailOTPPepper) (id, code string, digest []byte) {
	t.Helper()
	code, err := randomNumericCode(rand.Reader, emailOTPDigits)
	if err != nil {
		t.Fatal(err)
	}
	id = uuid.NewString()
	if digest, err = pepper.digestFor(emailOTPDomain, id, code); err != nil {
		t.Fatal(err)
	}
	return id, code, digest
}

func TestEmailOTPPepperRefusesShortKeyMaterial(t *testing.T) {
	for _, length := range []int{0, 1, 31} {
		if _, err := NewEmailOTPPepper(config.NewSecret(strings.Repeat("x", length))); err == nil {
			t.Fatalf("a %d-byte pepper was accepted", length)
		}
	}
}

func TestIssuedCodeIsSixDigitsAndUniformOverTheSpace(t *testing.T) {
	pepper := testPepper(t, 'k')
	counts := map[byte]int{}
	const draws = 2000
	for i := 0; i < draws; i++ {
		_, code, _ := issued(t, pepper)
		if len(code) != emailOTPDigits {
			t.Fatalf("code %q is not %d digits", code, emailOTPDigits)
		}
		for i := 0; i < len(code); i++ {
			if code[i] < '0' || code[i] > '9' {
				t.Fatalf("code %q contains a non-digit", code)
			}
			counts[code[i]]++
		}
	}
	// Modular reduction over uniform bytes biases toward '0'..'5'. With
	// 2000*6 = 12000 digits the expected count per digit is 1200; a biased
	// generator lands far outside this band while an unbiased one is
	// overwhelmingly inside it.
	for digit := byte('0'); digit <= '9'; digit++ {
		if counts[digit] < 950 || counts[digit] > 1450 {
			t.Fatalf("digit %q appeared %d times in %d draws, which is not uniform",
				string(digit), counts[digit], draws*emailOTPDigits)
		}
	}
}

// TestStoredDigestIsNotAPlainHashOfTheCode is the central storage guarantee.
//
// A six-digit space is one million entries. If the stored value were any
// unkeyed function of the code alone, a database copy would be an offline
// dictionary attack completed in microseconds. The digest must depend on
// server-held key material that never enters the row.
func TestStoredDigestIsNotAPlainHashOfTheCode(t *testing.T) {
	pepper := testPepper(t, 'k')
	id, code, digest := issued(t, pepper)
	plain := sha256.Sum256([]byte(code))
	if bytes.Equal(digest, plain[:]) {
		t.Fatal("the stored digest is a bare SHA-256 of the code")
	}
	// And the right code with the wrong key must not find it either.
	other := testPepper(t, 'q')
	guess, err := other.digestFor(emailOTPDomain, id, code)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(guess, digest) {
		t.Fatal("a different pepper reproduced the stored digest")
	}
}

// TestDigestIsBoundToItsChallenge proves one recovered code is worth nothing
// against a different challenge, which is what keeps a single compromise from
// becoming a general forgery.
func TestDigestIsBoundToItsChallenge(t *testing.T) {
	pepper := testPepper(t, 'k')
	first, code, digest := issued(t, pepper)
	second, _, _ := issued(t, pepper)
	if first == second {
		t.Fatal("two challenges share an identifier")
	}
	if pepper.matches(emailOTPDomain, second, code, digest) {
		t.Fatal("a code matched a digest under the wrong challenge")
	}
	// Nor does a code of a sign-up open the form for a new password.
	if pepper.matches(codeKinds[resetCode].digestDomain, first, code, digest) {
		t.Fatal("a code matched a digest under the wrong purpose")
	}
	if !pepper.matches(emailOTPDomain, first, code, digest) {
		t.Fatal("a code did not match its own digest")
	}
}

func TestMatchesRejectsEveryWrongCode(t *testing.T) {
	pepper := testPepper(t, 'k')
	id, code, digest := issued(t, pepper)
	for _, wrong := range []string{"000000", "999999", code[:5] + string(rune('0'+(int(code[5]-'0')+1)%10)), "", "12345", "1234567"} {
		if wrong == code {
			continue
		}
		if pepper.matches(emailOTPDomain, id, wrong, digest) {
			t.Fatalf("wrong code %q matched", wrong)
		}
	}
}

// TestUnusablePepperFailsClosed proves an absent pepper issues nothing and
// accepts nothing, rather than silently degrading to an unkeyed digest.
func TestUnusablePepperFailsClosed(t *testing.T) {
	var absent EmailOTPPepper
	if _, err := absent.digestFor(emailOTPDomain, "11111111-1111-4111-8111-111111111111", "123456"); err != ErrOTPUnavailable {
		t.Fatalf("issuing with no pepper returned %v, want ErrOTPUnavailable", err)
	}
	if absent.matches(emailOTPDomain, "11111111-1111-4111-8111-111111111111", "123456", make([]byte, 32)) {
		t.Fatal("a match succeeded with no pepper")
	}
}

func TestNormalizeEmailOTPInputAcceptsWhatPeopleActuallyType(t *testing.T) {
	accepted := map[string]string{
		"482913":     "482913",
		"482 913":    "482913",
		"482-913":    "482913",
		" 4 8 2913 ": "482913",
		"4\t82913":   "482913",
	}
	for input, want := range accepted {
		got, ok := NormalizeEmailOTPInput(input)
		if !ok || got != want {
			t.Errorf("NormalizeEmailOTPInput(%q) = %q, %v; want %q, true", input, got, ok, want)
		}
	}
	for _, rejected := range []string{"", "12345", "1234567", "48291a", "abcdef", "48291٣", "482913 482913"} {
		if _, ok := NormalizeEmailOTPInput(rejected); ok {
			t.Errorf("NormalizeEmailOTPInput(%q) was accepted", rejected)
		}
	}
}

// TestMaskEmailShowsEnoughToRecogniseAndNotEnoughToRead keeps the verification
// screen honest without turning it into an address disclosure.
func TestMaskEmailShowsEnoughToRecogniseAndNotEnoughToRead(t *testing.T) {
	cases := map[string]string{
		// Case is normalized away: two spellings of one address must mask
		// identically, or the mask echoes the caller's own input back as a
		// distinguishing feature.
		"Ahmed@Example.com":    "ah***@e***.com",
		"ahmed@example.com":    "ah***@e***.com",
		"a@example.com":        "a***@e***.com",
		"student@alshimy.test": "st***@a***.test",
		"not-an-address":       "***",
		"@example.com":         "***",
		"user@localhost":       "us***@***",
		// A pasted address can begin with a direction mark of three bytes. Cut in
		// half, it showed broken characters on the page (note c668e35).
		"\u200Fahmed@example.com":        "ah***@e***.com",
		"\u2067 ahmed@example.com\u2069": "ah***@e***.com",
	}
	for input, want := range cases {
		if got := MaskEmail(input); got != want {
			t.Errorf("MaskEmail(%q) = %q, want %q", input, got, want)
		}
	}
	// Whatever the shape, the full local part must never survive intact.
	if strings.Contains(MaskEmail("longlocalpart@example.com"), "longlocalpart") {
		t.Fatal("the local part survived masking")
	}
}

// TestResendCooldownIsDerivedFromIssueTime keeps the countdown the screen
// renders and the refusal the server applies on one clock.
func TestResendCooldownIsDerivedFromIssueTime(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	challenge := (&EmailCodes{ttl: 10 * time.Minute}).challenge(signUpCode, "id", now)
	if !challenge.ResendAvailableAt.Equal(now.Add(EmailOTPResendCooldown)) {
		t.Fatalf("resend available at %v, want %v", challenge.ResendAvailableAt, now.Add(EmailOTPResendCooldown))
	}
	if !challenge.ExpiresAt.Equal(now.Add(10 * time.Minute)) {
		t.Fatalf("expiry %v, want %v", challenge.ExpiresAt, now.Add(10*time.Minute))
	}
}
