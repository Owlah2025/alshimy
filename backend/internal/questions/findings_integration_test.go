//go:build integration

package questions

import (
	"slices"
	"strings"
	"testing"
)

// FR-032: what may say who asked is found in every spelling that people use.
func TestWhatMaySayWhoAsked(t *testing.T) {
	f := newFixture(t)
	const name = "أحمد عبد الله"
	for text, want := range map[string][]string{
		// The name: other spellings, and with one or two letters in front.
		"سؤال من أحمد":                       {"name أحمد"},
		"سؤال من احمد وإحمد":                 {"name احمد", "name وإحمد"},
		"قال أَحْمَدُ في سؤاله":              {"name أَحْمَدُ"},
		"رد لأحمد ولأحمد وبأحمد فلأحمد":      {"name لأحمد", "name ولأحمد", "name وبأحمد", "name فلأحمد"},
		"أحمد سأل، وأحمد رد، وأحمد شكر":      {"name أحمد", "name وأحمد"},
		"سؤال من عبدالله":                    {"name عبدالله"},
		"الحمد لله":                          {"name لله"},
		"هل الأحمدي مذهب؟":                   nil,
		"سؤال عن الصلاة":                     nil,
		"سؤال من عبد الله تجريبي":            {"name عبد", "name الله"},
		"سؤال من العبد الفقير":               nil,
		"سؤال تجريبي ﷺ":                      nil,
		"":                                   nil,
		"سؤال من «أحمد»، ومن (أحمد) كمان.":   {"name أحمد"},
		"سؤال تجريبي عن Ahmed":               nil,
		"مكتوب asker@example.com هنا":        {"email asker@example.com"},
		"إيميلي:asker+tag@mail.example.com.": {"email asker+tag@mail.example.com"},
		"asker＠example.com":                  {"email asker＠example.com"},
		// Numbers in both kinds of digits, with what people put between them.
		"رقمي 01001234567 شكرًا":          {"phone 01001234567"},
		"رقمي 0100 123 4567":              {"phone 0100 123 4567"},
		"رقمي ٠١٠٠-١٢٣-٤٥٦٧":              {"phone ٠١٠٠-١٢٣-٤٥٦٧"},
		"رقمي +20 (100) 123.45.67":        {"phone +20 (100) 123.45.67"},
		"رقمي ۰۱۰۰ ۱۲۳ ۴۵۶۷، كلمني":       {"phone ۰۱۰۰ ۱۲۳ ۴۵۶۷"},
		"الحديث 1234567":                  nil,
		"سنة 2026 والآية 255 من السورة 2": nil,
		// Links, also without their beginning, and names of accounts.
		"شوف https://example.com/a?b=c.": {"link https://example.com/a?b=c"},
		"شوف www.example.com/page":       {"link www.example.com/page"},
		"شوف t.me/someone_else":          {"link t.me/someone_else"},
		"كلمني على @someone_else":        {"link @someone_else"},
		"wa.me/201001234567":             {"link wa.me/201001234567"},
		// Several things keep their order.
		"أحمد، 01001234567، asker@example.com": {"name أحمد", "phone 01001234567", "email asker@example.com"},
	} {
		found, err := findPersonal(f.ctx, f.pool, name, []Finding{{Where: "body", Text: text}})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, one := range found {
			if one.Where != "body" || !strings.Contains(text, one.Text) {
				t.Errorf("%q: %+v does not stand there", text, one)
			}
			got = append(got, one.Kind+" "+one.Text)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: found %q, want %q", text, got, want)
		}
	}

	for _, spelling := range []struct {
		name, text string
		found      bool
	}{
		// The article goes behind a ل, and people write the name like «على» without a dot.
		{"السيد", "سؤال للسيد هنا", true},
		{"السيد", "سؤال وللسيد هنا", true},
		{"اللبان", "سؤال للبان هنا", true},
		{"علي", "سؤال على الصلاة", true},
		{"عبدالله", "سؤال من عبد الله", true},
		{"فاطمة", "سؤال لفاطمه", true},
		{"محمد-أمين", "سؤال من أمين", true},
		{"Sami Ali", "a question of SAMI", true},
		// Two letters are in too many words, and nobody said a name at all.
		{"مي", "سؤال من مي", false},
		{"", "سؤال من أحمد", false},
		{" ", "سؤال من أحمد", false},
	} {
		found, err := findPersonal(f.ctx, f.pool, spelling.name, []Finding{{Where: "title", Text: spelling.text}})
		if err != nil {
			t.Fatal(err)
		}
		if (len(found) == 1 && found[0].Kind == FoundName) != spelling.found || len(found) > 1 {
			t.Errorf("%q in %q: %+v", spelling.name, spelling.text, found)
		}
	}

	// One place in each text, and each named with its text.
	found, err := findPersonal(f.ctx, f.pool, name, []Finding{{Where: "title", Text: "سؤال أحمد"}, {Where: "body"}, {Where: "answer", Text: "رد أحمد"}})
	if err != nil || !slices.Equal(found, []Finding{{"title", FoundName, "أحمد"}, {"answer", FoundName, "أحمد"}}) {
		t.Errorf("in several texts: %+v, %v", found, err)
	}
}

// Errors end up in logs, and a finding is a detail of somebody (FR-039).
func TestTheRefusalNamesNoFinding(t *testing.T) {
	refusal := &PersonalDetailsError{Findings: []Finding{{"title", FoundPhone, "01001234567"}}}
	if strings.Contains(refusal.Error(), "0100") {
		t.Errorf("the error says %q", refusal)
	}
}
