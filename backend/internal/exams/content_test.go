package exams

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

func optional[T any](value T) *T { return &value }

func testID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// choice, trueFalse and essay are whole questions with invented texts.
func choice(n int) Question {
	return Question{
		ID: testID(n), Kind: KindChoice, Text: fmt.Sprintf("سؤال تجريبي %d", n),
		Options: []Option{{testID(100*n + 1), "اختيار 1"}, {testID(100*n + 2), "اختيار 2"}, {testID(100*n + 3), "اختيار 3"}},
		Right:   optional(testID(100*n + 2)), Explanation: optional("شرح تجريبي"),
	}
}

func trueFalse(n int) Question {
	return Question{ID: testID(n), Kind: KindTrueFalse, Text: fmt.Sprintf("سؤال تجريبي %d", n), Right: optional("true")}
}

func essay(n, points int) Question {
	return Question{
		ID: testID(n), Kind: KindEssay, Text: fmt.Sprintf("سؤال تجريبي %d", n), Points: optional(points), MaxLength: optional(1500),
		Notes: optional("[نقاط الإجابة النموذجية]"),
	}
}

func copyOf(t *testing.T, document Content) Content {
	t.Helper()
	var copied Content
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &copied); err != nil {
		t.Fatal(err)
	}
	return copied
}

// T028, FR-016: every limit of data-model.md, on it and one past it.
func TestTheLimitsOfAQuestion(t *testing.T) {
	letters := func(n int) string { return strings.Repeat("ح", n) }
	options := func(n int) (all []Option) {
		for i := range n {
			all = append(all, Option{testID(i + 1), fmt.Sprintf("اختيار %d", i+1)})
		}
		return all
	}
	changed := func(q Question, change func(*Question)) Question {
		change(&q)
		return q
	}
	for name, test := range map[string]struct {
		question Question
		field    string // "" is accepted
		code     string
	}{
		"a whole choice":                  {choice(1), "", ""},
		"a whole true or false":           {trueFalse(1), "", ""},
		"a whole essay":                   {essay(1, 5), "", ""},
		"an unknown kind":                 {changed(choice(1), func(q *Question) { q.Kind = "match" }), "kind", content.CodeInvalid},
		"no kind":                         {changed(choice(1), func(q *Question) { q.Kind = "" }), "kind", content.CodeInvalid},
		"an id that is none":              {changed(choice(1), func(q *Question) { q.ID = "1" }), "id", content.CodeInvalid},
		"an id in capitals":               {changed(choice(1), func(q *Question) { q.ID = "ABCDEF00-0000-4000-8000-000000000001" }), "id", content.CodeInvalid},
		"no text yet":                     {changed(choice(1), func(q *Question) { q.Text = "" }), "", ""},
		"the longest text":                {changed(choice(1), func(q *Question) { q.Text = letters(1000) }), "", ""},
		"a text too long":                 {changed(choice(1), func(q *Question) { q.Text = letters(1001) }), "text", content.CodeTooLong},
		"a text with a null":              {changed(choice(1), func(q *Question) { q.Text = "سؤال\x00تجريبي" }), "text", content.CodeInvalid},
		"a text that is not UTF-8":        {changed(choice(1), func(q *Question) { q.Text = "سؤال\xff" }), "text", content.CodeInvalid},
		"no options yet":                  {changed(choice(1), func(q *Question) { q.Options, q.Right = nil, nil }), "", ""},
		"one option":                      {changed(choice(1), func(q *Question) { q.Options, q.Right = options(1), nil }), "", ""},
		"six options":                     {changed(choice(1), func(q *Question) { q.Options, q.Right = options(6), nil }), "", ""},
		"seven options":                   {changed(choice(1), func(q *Question) { q.Options, q.Right = options(7), nil }), "options", content.CodeTooLong},
		"an empty option":                 {changed(choice(1), func(q *Question) { q.Options[1].Text = " " }), "", ""},
		"the longest option":              {changed(choice(1), func(q *Question) { q.Options[1].Text = letters(300) }), "", ""},
		"an option too long":              {changed(choice(1), func(q *Question) { q.Options[1].Text = letters(301) }), "options", content.CodeTooLong},
		"an option without an id":         {changed(choice(1), func(q *Question) { q.Options[1].ID = "" }), "options", content.CodeInvalid},
		"two options with one id":         {changed(choice(1), func(q *Question) { q.Options[0].ID = q.Options[1].ID }), "options", content.CodeInvalid},
		"no right answer yet":             {changed(choice(1), func(q *Question) { q.Right = nil }), "", ""},
		"a right answer of nowhere":       {changed(choice(1), func(q *Question) { q.Right = optional(testID(999)) }), "right", content.CodeInvalid},
		"a right answer that is neither":  {changed(trueFalse(1), func(q *Question) { q.Right = optional("maybe") }), "right", content.CodeInvalid},
		"no right answer of true, false":  {changed(trueFalse(1), func(q *Question) { q.Right = nil }), "", ""},
		"the longest explanation":         {changed(choice(1), func(q *Question) { q.Explanation = optional(letters(1000)) }), "", ""},
		"an explanation too long":         {changed(trueFalse(1), func(q *Question) { q.Explanation = optional(letters(1001)) }), "explanation", content.CodeTooLong},
		"options of true or false":        {changed(trueFalse(1), func(q *Question) { q.Options = options(2) }), "options", content.CodeInvalid},
		"options of an essay":             {changed(essay(1, 5), func(q *Question) { q.Options = options(2) }), "options", content.CodeInvalid},
		"a right answer of an essay":      {changed(essay(1, 5), func(q *Question) { q.Right = optional("true") }), "right", content.CodeInvalid},
		"an explanation of an essay":      {changed(essay(1, 5), func(q *Question) { q.Explanation = optional("شرح") }), "explanation", content.CodeInvalid},
		"points of a choice":              {changed(choice(1), func(q *Question) { q.Points = optional(2) }), "points", content.CodeInvalid},
		"a length of true or false":       {changed(trueFalse(1), func(q *Question) { q.MaxLength = optional(200) }), "max_length", content.CodeInvalid},
		"notes of a choice":               {changed(choice(1), func(q *Question) { q.Notes = optional("ملاحظة") }), "notes", content.CodeInvalid},
		"an essay for a point":            {essay(1, 1), "", ""},
		"an essay for a hundred":          {essay(1, 100), "", ""},
		"an essay for nothing":            {essay(1, 0), "points", content.CodeInvalid},
		"an essay for more than hundred":  {essay(1, 101), "points", content.CodeInvalid},
		"an essay without points":         {changed(essay(1, 5), func(q *Question) { q.Points = nil }), "points", content.CodeRequired},
		"an essay without a length":       {changed(essay(1, 5), func(q *Question) { q.MaxLength = nil }), "max_length", content.CodeRequired},
		"the shortest longest answer":     {changed(essay(1, 5), func(q *Question) { q.MaxLength = optional(100) }), "", ""},
		"a longest answer that is short":  {changed(essay(1, 5), func(q *Question) { q.MaxLength = optional(99) }), "max_length", content.CodeInvalid},
		"the longest longest answer":      {changed(essay(1, 5), func(q *Question) { q.MaxLength = optional(5000) }), "", ""},
		"a longest answer beyond storing": {changed(essay(1, 5), func(q *Question) { q.MaxLength = optional(5001) }), "max_length", content.CodeInvalid},
		"the longest notes":               {changed(essay(1, 5), func(q *Question) { q.Notes = optional(letters(3000)) }), "", ""},
		"notes too long":                  {changed(essay(1, 5), func(q *Question) { q.Notes = optional(letters(3001)) }), "notes", content.CodeTooLong},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := test.question.checked()
			var field *content.FieldError
			switch {
			case test.field == "" && err != nil:
				t.Errorf("refused: %v", err)
			case test.field != "" && (!errors.As(err, &field) || *field != content.FieldError{Field: test.field, Code: test.code}):
				t.Errorf("answered %v, not %s %s", err, test.field, test.code)
			}
		})
	}
}

// What is stored has no edges and no empty texts, and nothing of another kind.
func TestAQuestionIsStoredTidily(t *testing.T) {
	q := choice(1)
	q.Text, q.Options[0].Text, q.Explanation = "  سؤال تجريبي 1\n", "\tاختيار 1 ", optional("  ")
	stored, err := q.checked()
	if err != nil {
		t.Fatal(err)
	}
	if stored.Text != "سؤال تجريبي 1" || stored.Options[0].Text != "اختيار 1" || stored.Explanation != nil {
		t.Errorf("stored %+v", stored)
	}
	if q.Options[0].Text != "\tاختيار 1 " {
		t.Error("the question of the caller changed with it")
	}
	lines := essay(2, 5)
	lines.Text = "سؤال تجريبي 2\r\nسطر تاني"
	if stored, err := lines.checked(); err != nil || stored.Text != "سؤال تجريبي 2\nسطر تاني" {
		t.Errorf("a text of two lines: %+v, %v", stored, err)
	}
	for name, question := range map[string]Question{"choice": choice(1), "true_false": trueFalse(1), "essay": essay(1, 5)} {
		encoded, err := json.Marshal(question)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(encoded, &fields); err != nil {
			t.Fatal(err)
		}
		want := map[string][]string{
			"choice":     {"explanation", "id", "kind", "options", "right", "text"},
			"true_false": {"explanation", "id", "kind", "right", "text"},
			"essay":      {"id", "kind", "max_length", "notes", "points", "text"},
		}[name]
		got := make([]string, 0, len(fields))
		for field := range fields {
			got = append(got, field)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("a %s is stored with %v, not %v", name, got, want)
		}
	}
}

// FR-018: whatever is missing before publishing is named, with its place, all at once.
func TestWhatIsMissing(t *testing.T) {
	complete := Settings{DurationMin: optional(20), MaxAttempts: optional(3), PassPct: 60, Shuffle: true, Reveal: RevealFinal}
	whole := Content{Questions: []Question{choice(1), trueFalse(2), essay(3, 5)}}
	if missing := Missing(whole, complete); len(missing) != 0 {
		t.Errorf("a whole exam misses %+v", missing)
	}
	if got, want := Missing(Content{}, Settings{}), []Gap{{nil, GapQuestions}, {nil, GapDuration}, {nil, GapAttempts}}; !reflect.DeepEqual(got, want) {
		t.Errorf("an empty exam misses %+v", got)
	}
	for name, test := range map[string]struct {
		change func(*Question)
		index  int
		want   []string
	}{
		"no text":              {func(q *Question) { q.Text = "" }, 0, []string{GapText}},
		"a text of two":        {func(q *Question) { q.Text = "ما" }, 2, []string{GapText}},
		"a text of three":      {func(q *Question) { q.Text = "متى" }, 1, nil},
		"no right option":      {func(q *Question) { q.Right = nil }, 0, []string{GapRight}},
		"neither true, false":  {func(q *Question) { q.Right = nil }, 1, []string{GapRight}},
		"one option":           {func(q *Question) { q.Options, q.Right = q.Options[:1], nil }, 0, []string{GapOptions, GapRight}},
		"no option":            {func(q *Question) { q.Options, q.Right = nil, nil }, 0, []string{GapOptions, GapRight}},
		"an empty option":      {func(q *Question) { q.Options[2].Text = "" }, 0, []string{GapOptionText}},
		"two options the same": {func(q *Question) { q.Options[2].Text = q.Options[0].Text }, 0, []string{GapSameOptions}},
		"the same but for spaces": {func(q *Question) {
			q.Options[0].Text, q.Options[2].Text = "كلمة  واحدة", "كلمة واحدة"
		}, 0, []string{GapSameOptions}},
		"two empty options are not the same one": {func(q *Question) { q.Options[0].Text, q.Options[2].Text = "", "" }, 0, []string{GapOptionText}},
	} {
		t.Run(name, func(t *testing.T) {
			document := copyOf(t, whole)
			test.change(&document.Questions[test.index])
			var want []Gap
			for _, what := range test.want {
				want = append(want, Gap{&document.Questions[test.index].ID, what})
			}
			if got := Missing(document, complete); !reflect.DeepEqual(got, want) {
				t.Errorf("misses %+v, not %+v", got, want)
			}
		})
	}
	broken := copyOf(t, whole)
	broken.Questions[0].Right, broken.Questions[2].Text = nil, ""
	noTime := complete
	noTime.DurationMin = nil
	if got, want := Missing(broken, noTime), []Gap{
		{&broken.Questions[0].ID, GapRight}, {&broken.Questions[2].ID, GapText}, {nil, GapDuration},
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("several at once: %+v", got)
	}
}

// FR-019: each single change is structure or wording, alone and together with every other one.
func TestWhatKindOfChange(t *testing.T) {
	published := Content{Questions: []Question{choice(1), trueFalse(2), essay(3, 5), choice(4)}}
	type change struct {
		name string
		kind Change
		make func(*Content)
	}
	changes := []change{
		{"the text of a question", Wording, func(c *Content) { c.Questions[0].Text += "؟" }},
		{"the text of an option", Wording, func(c *Content) { c.Questions[0].Options[0].Text += "." }},
		{"an explanation", Wording, func(c *Content) { c.Questions[0].Explanation = optional("شرح تاني") }},
		{"an explanation that is new", Wording, func(c *Content) { c.Questions[1].Explanation = optional("شرح") }},
		{"notes for the grader", Wording, func(c *Content) { c.Questions[2].Notes = nil }},
		{"the right option", Structure, func(c *Content) { c.Questions[0].Right = &c.Questions[0].Options[0].ID }},
		{"true or false", Structure, func(c *Content) { c.Questions[1].Right = optional("false") }},
		{"points", Structure, func(c *Content) { c.Questions[2].Points = optional(6) }},
		{"the longest answer", Structure, func(c *Content) { c.Questions[2].MaxLength = optional(1000) }},
		{"an option more", Structure, func(c *Content) {
			c.Questions[0].Options = append(c.Questions[0].Options, Option{testID(777), "اختيار 4"})
		}},
		{"the order of the options", Structure, func(c *Content) { slices.Reverse(c.Questions[3].Options) }},
		{"another option in its place", Structure, func(c *Content) { c.Questions[3].Options[0].ID = testID(778) }},
		{"the order of the questions", Structure, func(c *Content) {
			c.Questions[1], c.Questions[2] = c.Questions[2], c.Questions[1]
		}},
	}
	if got := Compare(published, copyOf(t, published)); got != None {
		t.Errorf("a copy differs: %q", got)
	}
	for i, one := range changes {
		changed := copyOf(t, published)
		one.make(&changed)
		if got := Compare(published, changed); got != one.kind {
			t.Errorf("%s: %q, not %q", one.name, got, one.kind)
		}
		// The order goes last: the others name their question by its place.
		for _, other := range changes[i+1:] {
			both := copyOf(t, published)
			one.make(&both)
			other.make(&both)
			want := Wording
			if one.kind == Structure || other.kind == Structure {
				want = Structure
			}
			if got := Compare(published, both); got != want {
				t.Errorf("%s and %s: %q, not %q", one.name, other.name, got, want)
			}
		}
	}
	for name, make := range map[string]func(*Content){
		"a question more":  func(c *Content) { c.Questions = append(c.Questions, trueFalse(9)) },
		"a question less":  func(c *Content) { c.Questions = c.Questions[:3] },
		"another question": func(c *Content) { c.Questions[1] = trueFalse(9) },
		"another kind": func(c *Content) {
			c.Questions[1] = essay(2, 1)
		},
	} {
		changed := copyOf(t, published)
		make(&changed)
		if got := Compare(published, changed); got != Structure {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// FR-034, research R12: nothing is rounded, for every pass mark and every total to 200.
func TestThePointsThatPass(t *testing.T) {
	for passPct := 1; passPct <= 100; passPct++ {
		for total := 1; total <= 200; total++ {
			needed := PointsToPass(passPct, total)
			if needed < 1 || needed > total {
				t.Fatalf("%d%% of %d asks for %d points", passPct, total, needed)
			}
			if !Passes(needed, total, passPct) || Passes(needed-1, total, passPct) {
				t.Fatalf("%d%% of %d: %d is not the first that passes", passPct, total, needed)
			}
			// Exact, in fractions that have no rounding: the share of points is at least the pass mark.
			for _, points := range []int{needed - 1, needed} {
				if Passes(points, total, passPct) != (float64(points)/float64(total) >= float64(passPct)/100-1e-12) {
					t.Fatalf("%d of %d at %d%%", points, total, passPct)
				}
			}
			if Percent(needed-1, total) > passPct || Percent(needed, total) < passPct {
				t.Fatalf("%d of %d is shown as %d%% at a pass mark of %d%%", needed, total, Percent(needed, total), passPct)
			}
		}
	}
	for _, test := range []struct{ points, total, percent int }{{0, 7, 0}, {13, 15, 86}, {599, 1000, 59}, {7, 7, 100}, {2, 3, 66}} {
		if got := Percent(test.points, test.total); got != test.percent {
			t.Errorf("%d of %d is %d%%, not %d%%", test.points, test.total, got, test.percent)
		}
	}
}

func TestTheTotals(t *testing.T) {
	document := Content{Questions: []Question{choice(1), essay(2, 7), trueFalse(3), essay(4, 100), choice(5)}}
	if got, want := document.totals(), (totals{Questions: 5, Essays: 2, Points: 110, EssayPoints: 107}); got != want {
		t.Errorf("counted %+v, not %+v", got, want)
	}
	if got := (Content{}).totals(); got != (totals{}) {
		t.Errorf("nothing counts as %+v", got)
	}
	most := Content{}
	for i := range MaxQuestions {
		most.Questions = append(most.Questions, essay(i+1, MaxEssayPoints))
	}
	if got := most.totals().Points; got != 10_000 || got > 32_767 {
		t.Errorf("the largest exam has %d points", got)
	}
}
