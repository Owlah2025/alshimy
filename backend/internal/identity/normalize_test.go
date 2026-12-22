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
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NormalizeEmail(input); !errors.Is(err, ErrInvalidEmail) {
				t.Fatalf("expected ErrInvalidEmail for %q, got %v", input, err)
			}
		})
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
