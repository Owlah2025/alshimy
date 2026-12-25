package questions

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

const (
	testBody  = "سؤال تجريبي طويل كفاية"
	testEmail = "asker@example.com"
)

func text(value string) *string { return &value }

func submission() Submission {
	return Submission{RequestID: "7f1f4f0e-0000-4000-8000-000000000001", Email: testEmail, Body: testBody, Channel: ByEmail}
}

// refused lists "field CODE" of every refused field, in the order of the form.
func refused(err error) []string {
	var fields FieldErrors
	if !errors.As(err, &fields) {
		return nil
	}
	var names []string
	for _, field := range fields {
		names = append(names, field.Field+" "+field.Code)
	}
	return names
}

func TestWhatASubmissionMayHold(t *testing.T) {
	name := strings.Repeat("ن", 80)
	for label, test := range map[string]struct {
		change func(*Submission)
		want   []string
	}{
		"as it is":             {func(*Submission) {}, nil},
		"no address":           {func(s *Submission) { s.Email = " " }, []string{"email REQUIRED"}},
		"no address at all":    {func(s *Submission) { s.Email = "asker" }, []string{"email INVALID_VALUE"}},
		"letters not in ASCII": {func(s *Submission) { s.Email = "سائل@example.com" }, []string{"email INVALID_VALUE"}},
		"a dotted i":           {func(s *Submission) { s.Email = "ask\u0130r@example.com" }, []string{"email INVALID_VALUE"}},
		"two addresses":        {func(s *Submission) { s.Email = "a@example.com,b@example.com" }, []string{"email INVALID_VALUE"}},
		// 254 is what a mailbox may have; the database holds no more.
		"254 characters of address": {func(s *Submission) { s.Email = longAddress(254) }, nil},
		"255 characters of address": {func(s *Submission) { s.Email = longAddress(255) }, []string{"email INVALID_VALUE"}},

		"14 characters":    {func(s *Submission) { s.Body = strings.Repeat("س", 14) }, []string{"body TOO_SHORT"}},
		"15 characters":    {func(s *Submission) { s.Body = strings.Repeat("س", 15) }, nil},
		"1,500 characters": {func(s *Submission) { s.Body = strings.Repeat("س", 1500) }, nil},
		"1,501 characters": {func(s *Submission) { s.Body = strings.Repeat("س", 1501) }, []string{"body TOO_LONG"}},
		// A picture sign counts once here, twice in the browser's own length.
		"1,500 signs outside the first plane": {func(s *Submission) { s.Body = strings.Repeat("🌙", 1500) }, nil},
		"nothing but blanks":                  {func(s *Submission) { s.Body = strings.Repeat(" ", 40) }, []string{"body TOO_SHORT"}},
		"nothing but invisible marks":         {func(s *Submission) { s.Body = strings.Repeat("\u200f\u200b", 40) }, []string{"body TOO_SHORT"}},
		"14 characters and marks":             {func(s *Submission) { s.Body = strings.Repeat("س\u200f", 14) }, []string{"body TOO_SHORT"}},
		"1,500 characters and marks":          {func(s *Submission) { s.Body = strings.Repeat("س\u200f", 1500) }, nil},

		"a name of 80":           {func(s *Submission) { s.Name = &name }, nil},
		"a name of 81":           {func(s *Submission) { s.Name = text(name + "ن") }, []string{"name TOO_LONG"}},
		"a name of blanks":       {func(s *Submission) { s.Name = text(" \u200f ") }, nil},
		"no such way":            {func(s *Submission) { s.Channel = "sms" }, []string{"channel INVALID_VALUE"}},
		"no way":                 {func(s *Submission) { s.Channel = "" }, []string{"channel REQUIRED"}},
		"a علم that is no id":    {func(s *Submission) { s.CategoryID = text("فقه") }, []string{"category_id UNKNOWN_REFERENCE"}},
		"an id in another shape": {func(s *Submission) { s.CategoryID = text("{7f1f4f0e-0000-4000-8000-000000000001}") }, []string{"category_id UNKNOWN_REFERENCE"}},
		"everything wrong": {func(s *Submission) {
			*s = Submission{RequestID: s.RequestID, Name: text(name + "ن"), CategoryID: text("x")}
		},
			[]string{"email REQUIRED", "body TOO_SHORT", "category_id UNKNOWN_REFERENCE", "channel REQUIRED", "name TOO_LONG"}},
	} {
		t.Run(label, func(t *testing.T) {
			input := submission()
			test.change(&input)
			_, err := input.clean()
			got := refused(err)
			slices.Sort(got)
			slices.Sort(test.want)
			if !slices.Equal(got, test.want) {
				t.Errorf("refused %v, want %v", got, test.want)
			}
			if err != nil && (strings.Contains(err.Error(), "@") || strings.ContainsFunc(err.Error(), func(r rune) bool { return r > 127 })) {
				t.Error("the error repeats what was typed")
			}
		})
	}
}

func longAddress(length int) string {
	const local, end = "asker@", ".com"
	rest := length - len(local) - len(end)
	var labels []string
	for rest > 0 {
		label := min(rest, 60)
		if rest-label == 1 {
			label--
		}
		labels = append(labels, strings.Repeat("a", label))
		rest -= label + 1
	}
	return local + strings.Join(labels, ".") + end
}

func TestWhatIsKeptOfASubmission(t *testing.T) {
	if got := len(longAddress(254)); got != 254 {
		t.Fatalf("the long address has %d characters", got)
	}
	input := submission()
	input.Email = " \u200fAsker.Name+tag@Example.com\u200e "
	input.Name = text(" \u202bسائل\n تجريبي\u202c ")
	input.Body = "\r\n\u200f سطر ١٢٣ أول\r\n\r\nسطر\u0000 تاني\tله\u200d\ufeff باقي\rوتالت\u2028 \n"
	category := "7F1F4F0E-0000-4000-8000-000000000001"
	input.CategoryID = &category
	kept, err := input.clean()
	if err != nil {
		t.Fatal(err)
	}
	if kept.email != "Asker.Name+tag@Example.com" || kept.normalized != "asker.name+tag@example.com" {
		t.Errorf("address %q, %q", kept.email, kept.normalized)
	}
	if kept.name == nil || *kept.name != "سائل  تجريبي" {
		t.Errorf("name %q", *kept.name)
	}
	if want := "سطر ١٢٣ أول\n\nسطر تاني له باقي\nوتالت"; kept.body != want {
		t.Errorf("body %q, want %q", kept.body, want)
	}
	if kept.category == nil || *kept.category != uuid.MustParse(category) {
		t.Errorf("category %v", kept.category)
	}

	input = submission()
	input.Name = text(" ")
	if kept, err := input.clean(); err != nil || kept.name != nil {
		t.Errorf("a blank name is kept as %v (%v)", kept.name, err)
	}
}

// Without an id of its own a press could not be told from a second one.
func TestAPressHasAnID(t *testing.T) {
	for _, id := range []string{"", "x", "{7f1f4f0e-0000-4000-8000-000000000001}", "00000000-0000-0000-0000-000000000000"} {
		input := submission()
		input.RequestID = id
		if _, err := input.press(); !slices.Equal(refused(err), []string{"request_id " + content.CodeInvalid}) {
			t.Errorf("%q: %v", id, err)
		}
	}
}

// The day begins at midnight in Cairo, in winter two hours before UTC, in summer
// three, and at both changes of the clock (the last Friday of April at 00:00,
// the last Thursday of October at 24:00).
func TestTheDayInCairo(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	for moment, want := range map[string]string{
		"2026-12-25T21:59:59Z": "2026-12-25",
		"2026-12-25T22:00:00Z": "2026-12-26",
		"2026-07-01T20:59:59Z": "2026-07-01",
		"2026-07-01T21:00:00Z": "2026-07-02",
		// 24 April 2026: 00:00 becomes 01:00.
		"2026-04-23T21:59:59Z": "2026-04-23",
		"2026-04-23T22:00:00Z": "2026-04-24",
		"2026-04-24T20:59:59Z": "2026-04-24",
		"2026-04-24T21:00:00Z": "2026-04-25",
		// 29 October 2026 has its last hour twice.
		"2026-10-29T20:30:00Z": "2026-10-29",
		"2026-10-29T21:30:00Z": "2026-10-29",
		"2026-10-29T22:00:00Z": "2026-10-30",
	} {
		at, err := time.Parse(time.RFC3339, moment)
		if err != nil {
			t.Fatal(err)
		}
		if got := dayIn(cairo, at); got != want {
			t.Errorf("%s is on %s, want %s", moment, got, want)
		}
	}
}
