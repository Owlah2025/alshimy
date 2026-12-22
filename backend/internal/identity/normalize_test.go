package identity

import (
	"errors"
	"testing"
)

func TestNormalizeEmailAccepts(t *testing.T) {
	tests := map[string]string{
		"lowercases":                   "Admin@Alshimy.Example",
		"trims surrounding space":      "  admin@alshimy.example  ",
		"trims a trailing newline":     "admin@alshimy.example\n",
		"keeps a plus tag":             "admin+launch@alshimy.example",
		"keeps dots in the local part": "first.last@alshimy.example",
	}

	want := map[string]string{
		"lowercases":                   "admin@alshimy.example",
		"trims surrounding space":      "admin@alshimy.example",
		"trims a trailing newline":     "admin@alshimy.example",
		"keeps a plus tag":             "admin+launch@alshimy.example",
		"keeps dots in the local part": "first.last@alshimy.example",
	}

	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := NormalizeEmail(input)
			if err != nil {
				t.Fatalf("normalizing %q: %v", input, err)
			}
			if got != want[name] {
				t.Fatalf("normalized to %q, want %q", got, want[name])
			}
		})
	}
}

// Surrounding whitespace is trimmed; whitespace *inside* the address is not a
// formatting artifact and must be rejected rather than quietly accepted.
func TestNormalizeEmailRejects(t *testing.T) {
	for name, input := range map[string]string{
		"empty":              "",
		"only whitespace":    "   ",
		"no at sign":         "not-an-address",
		"nothing before at":  "@alshimy.example",
		"nothing after at":   "admin@",
		"domain without dot": "admin@localhost",
		"inner space":        "ad min@alshimy.example",
		"inner newline":      "admin\n@alshimy.example",
		"inner tab":          "admin\t@alshimy.example",
		// Go and PostgreSQL lowercase these two to an ASCII "i" and "k" (BR-A7).
		"dotted I in the domain":         "admin@alsh\u0130my.example",
		"dotted I before the at":         "adm\u0130n@alshimy.example",
		"Kelvin sign in the domain":      "admin@mar\u212Aaz.example",
		"Kelvin sign before the at":      "mar\u212A@alshimy.example",
		"dotless i":                      "adm\u0131n@alshimy.example",
		"Cyrillic look-alike":            "\u0430dmin@alshimy.example",
		"Arabic":                         "\u0623\u062D\u0645\u062F@alshimy.example",
		"zero-width space":               "admin\u200B@alshimy.example",
		"a byte that is no UTF-8 letter": "admin\xff@alshimy.example",
		// Direction marks are trimmed from the ends only, and nothing else invisible is.
		"direction mark before the at": "ad\u200Fmin@alshimy.example",
		"direction mark in the domain": "admin@alshimy\u200E.example",
		"zero-width space at the end":  "admin@alshimy.example\u200B",
		"only direction marks":         "\u200F\u200E",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NormalizeEmail(input); !errors.Is(err, ErrInvalidEmail) {
				t.Fatalf("expected ErrInvalidEmail for %q, got %v", input, err)
			}
		})
	}
}

// Text copied from an Arabic sentence can bring invisible direction marks along.
// They are dropped from the ends, like whitespace (BR-A7).
func TestNormalizeEmailTrimsDirectionMarksAtTheEnds(t *testing.T) {
	const want = "admin@alshimy.example"
	for _, input := range []string{
		"\u200F" + want, want + "\u200F", "\u200E" + want + "\u200E", "\u061C" + want,
		"\u202A" + want + "\u202C", "\u2067" + want + "\u2069", " \u200F " + want + "\u200F\n\u200E",
	} {
		if got, err := NormalizeEmail(input); err != nil || got != want {
			t.Errorf("%+q normalized to %+q (%v), want %q", input, got, err, want)
		}
	}
}

// undeliverable are addresses the email sender refuses, so no mail would ever
// reach them (BR-A7).
var undeliverable = map[string]string{
	"angle brackets":         "<admin@alshimy.example>",
	"a name and brackets":    "Name<admin@alshimy.example>",
	"a closing bracket":      "admin@alshimy.example>",
	"a dot at the end":       "admin@alshimy.example.",
	"two dots in a row":      "admin@alshimy..example",
	"two at signs":           "admin@@alshimy.example",
	"a comma":                "admin,b@alshimy.example",
	"quotes":                 "\"admin\"@alshimy.example",
	"a comment":              "admin@alshimy.example(site)",
	"a control character":    "admin\x01@alshimy.example",
	"a NUL before the at":    "admin\x00@alshimy.example",
	"a NUL at the end":       "admin@alshimy.example\x00",
	"a NUL and nothing else": "\x00",
}

func TestNormalizeEmailRefusesWhatTheSenderWould(t *testing.T) {
	for name, input := range undeliverable {
		t.Run(name, func(t *testing.T) {
			if _, err := NormalizeEmail(input); !errors.Is(err, ErrInvalidEmail) {
				t.Fatalf("expected ErrInvalidEmail for %q, got %v", input, err)
			}
		})
	}
	for _, input := range []string{"o'brien+launch@mail.alshimy.example", "a_b-c%d=e@alshimy.example", "1@2.example"} {
		if got, err := NormalizeEmail(input); err != nil || got != input {
			t.Errorf("%q normalized to %q (%v)", input, got, err)
		}
	}
}

// Two addresses differing only by case must normalize to the same value, which
// is what makes the accounts_normalized_email_key unique constraint meaningful.
func TestNormalizeEmailCollapsesCaseVariants(t *testing.T) {
	first, err := NormalizeEmail("Admin@Alshimy.Example")
	if err != nil {
		t.Fatalf("normalizing: %v", err)
	}
	second, err := NormalizeEmail("aDmIn@aLsHiMy.eXaMpLe")
	if err != nil {
		t.Fatalf("normalizing: %v", err)
	}
	if first != second {
		t.Fatalf("case variants normalized differently: %q vs %q", first, second)
	}
}
