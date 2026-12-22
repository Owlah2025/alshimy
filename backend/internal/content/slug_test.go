package content

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// The same rule as the slug check constraints in 0002_content.up.sql.
var databaseSlugFormat = regexp.MustCompile(`^[^\s/?#%]{1,80}$`)

func TestSlugify(t *testing.T) {
	cases := []struct {
		name, title, want string
	}{
		{"plain title", "شرح كتاب التوحيد", "شرح-كتاب-التوحيد"},
		{"diacritics removed", "شَرْحُ كِتَابِ التَّوْحِيدِ", "شرح-كتاب-التوحيد"},
		{"superscript alef removed", "الرحمٰن", "الرحمن"},
		{"quranic marks removed", "قُلۡ هُوَ", "قل-هو"},
		{"tatweel removed", "الفقـــــه", "الفقه"},
		{"hamza kept", "أصول الإيمان والآداب", "أصول-الإيمان-والآداب"},
		{"decomposed hamza kept", "ا\u0654صول ا\u0655يمان ا\u0653داب", "أصول-إيمان-آداب"},
		{"hamza kept after a diacritic", "ا\u064E\u0654صول", "أصول"},
		{"arabic-indic digits", "الدرس ١٢", "الدرس-12"},
		{"eastern arabic-indic digits", "الدرس ۴۵", "الدرس-45"},
		{"western digits", "الدرس 7", "الدرس-7"},
		{"punctuation collapses", "الفقه — (الطهارة)، المياه؟", "الفقه-الطهارة-المياه"},
		{"spaces collapse and trim", "  شرح \t\n  المتن  ", "شرح-المتن"},
		{"guillemets", "شرح «المتن»", "شرح-المتن"},
		{"url separators never survive", "أ/ب?ج#د%هـ&و", "أ-ب-ج-د-ه-و"},
		{"latin lowered", "Fiqh 101", "fiqh-101"},
		{"direction marks vanish", "شرح\u200F المتن\u200E", "شرح-المتن"},
		{"zero-width non-joiner does not split", "می\u200Cشود", "میشود"},
		{"only punctuation", "؟!…", ""},
		{"only diacritics", "\u064E\u0650", ""},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Slugify(tc.title)
			if got != tc.want {
				t.Fatalf("Slugify(%q) = %q, want %q", tc.title, got, tc.want)
			}
			if got != "" && !databaseSlugFormat.MatchString(got) {
				t.Errorf("%q would be refused by the database", got)
			}
			if again := Slugify(got); again != got {
				t.Errorf("not stable: Slugify(%q) = %q", got, again)
			}
		})
	}
}

func TestSlugifyLimitsTheLengthInCharacters(t *testing.T) {
	cases := map[string]string{
		"one long word":              strings.Repeat("ش", 200),
		"many words":                 strings.Repeat("شرح المتن ", 40),
		"separator at the limit":     strings.Repeat("ش", 79) + " " + strings.Repeat("م", 10),
		"separator after the limit":  strings.Repeat("ش", 80) + " " + strings.Repeat("م", 10),
		"one letter after separator": strings.Repeat("ش", 78) + " " + strings.Repeat("م", 10),
	}
	for name, title := range cases {
		t.Run(name, func(t *testing.T) {
			got := Slugify(title)
			if length := utf8.RuneCountInString(got); length > MaxSlugLength || length < 70 {
				t.Errorf("length = %d, want at most %d and nearly full", length, MaxSlugLength)
			}
			if strings.HasSuffix(got, "-") || strings.HasPrefix(got, "-") || strings.Contains(got, "--") {
				t.Errorf("stray hyphen in %q", got)
			}
			if !databaseSlugFormat.MatchString(got) {
				t.Errorf("%q would be refused by the database", got)
			}
		})
	}
}

func TestUniqueSlug(t *testing.T) {
	taken := func(slugs ...string) func(string) bool {
		set := make(map[string]bool, len(slugs))
		for _, slug := range slugs {
			set[slug] = true
		}
		return func(slug string) bool { return set[slug] }
	}
	long := strings.Repeat("ش", MaxSlugLength)
	cases := []struct {
		name  string
		base  string
		taken func(string) bool
		want  string
	}{
		{"free", "شرح-المتن", taken(), "شرح-المتن"},
		{"first clash", "شرح-المتن", taken("شرح-المتن"), "شرح-المتن-2"},
		{"second clash", "شرح-المتن", taken("شرح-المتن", "شرح-المتن-2"), "شرح-المتن-3"},
		{"a gap is reused", "شرح-المتن", taken("شرح-المتن", "شرح-المتن-3"), "شرح-المتن-2"},
		{"full-length base", long, taken(long), strings.Repeat("ش", MaxSlugLength-2) + "-2"},
		{
			"cut never leaves two hyphens",
			strings.Repeat("ش", 77) + "-مم", taken(strings.Repeat("ش", 77) + "-مم"),
			strings.Repeat("ش", 77) + "-2",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := UniqueSlug(tc.base, tc.taken)
			if got != tc.want {
				t.Fatalf("UniqueSlug = %q, want %q", got, tc.want)
			}
			if !databaseSlugFormat.MatchString(got) {
				t.Errorf("%q would be refused by the database", got)
			}
		})
	}
}
