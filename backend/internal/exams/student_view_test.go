package exams

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// The guard of what leaves (FR-032, SC-005): the names of every shape that a
// student gets, letter for letter as in contracts/http-api.md. A new field fails
// here until it stands there.
func TestTheShapesOfAStudent(t *testing.T) {
	contract, err := os.ReadFile("../../../specs/007-accounts-exams/contracts/http-api.md")
	if err != nil {
		t.Fatal(err)
	}
	const (
		named  = "title slug"
		scored = "points of"
		option = "id text"
	)
	standing := "state attempts_used attempts_left best best.id best.points best.total best.percent best.passed running"
	for _, shape := range []struct {
		name  string
		value any
		// says is the beginning of its line in the contract; own are its names there.
		says, own string
		// inside are the names within its parts, which have lines of their own.
		inside string
	}{
		{"paper", Paper{}, "paper", "holder continues seq remaining_ms duration_min series questions answers",
			under("series", named) + under("questions", "id kind text points options max_length") + under("questions.options", option)},
		{"asked", Asked{}, "asked", "id kind text points options max_length", under("options", option)},
		{"running", Running{}, "attempt    running", "state id series number attempts remaining_ms", under("series", named)},
		{"waiting", Waiting{}, "           waiting", "state id series number attempts submitted_at submitted_by reopened auto essays_of", under("series", named) + under("auto", scored)},
		{"graded", Graded{}, "           graded", "state id series number attempts submitted_at submitted_by standing points total percent passed auto essays essay_marks review review_after",
			under("series", named) + under("standing", standing) + under("auto", scored) + under("essays", scored) + under("essay_marks", scored+" comment") +
				under("review", "kind text options mine right explanation points of comment") + under("review.options", option)},
		{"reviewed", Reviewed{}, "reviewed", "kind text options mine right explanation points of comment", under("options", option)},
		{"standing", Standing{}, "standing", "state attempts_used attempts_left best running", under("best", "id points total percent passed")},
		{"line", Line{}, "line", "id number state remaining_ms submitted_at percent passed reopened", ""},
		{"mine", Mine{}, "mine", "series attempts", under("series", named) + standing + under("attempts", "id number state remaining_ms submitted_at percent passed reopened")},
	} {
		want := strings.Fields(shape.own + " " + shape.inside)
		slices.Sort(want)
		got := fieldNames(reflect.TypeOf(shape.value), "")
		slices.Sort(got)
		if !slices.Equal(got, slices.Compact(want)) {
			t.Errorf("%s has the fields\n%v\nand not\n%v", shape.name, got, want)
		}
		// The contract names the same ones, and no other at its first level.
		_, block, found := strings.Cut(string(contract), "\n"+shape.says+" ")
		if !found {
			t.Fatalf("the contract has no %s", shape.name)
		}
		block = block[strings.Index(block, "{"):]
		if named := firstLevel(block); !slices.Equal(named, strings.Fields(shape.own)) {
			t.Errorf("the contract gives %s the fields %v, not %v", shape.name, named, shape.own)
		}
	}
}

// under puts names below another one, with a space before and after.
func under(name, fields string) string {
	said := " "
	for _, field := range strings.Fields(fields) {
		said += name + "." + field + " "
	}
	return said
}

func fieldNames(kind reflect.Type, below string) []string {
	for kind.Kind() == reflect.Pointer || kind.Kind() == reflect.Slice {
		kind = kind.Elem()
	}
	if kind.Kind() != reflect.Struct || kind == reflect.TypeFor[time.Time]() {
		return nil
	}
	var names []string
	for i := range kind.NumField() {
		field := kind.Field(i)
		if field.Anonymous {
			names = append(names, fieldNames(field.Type, below)...)
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" {
			name = "WITHOUT A NAME: " + field.Name
		}
		names = append(names, below+name)
		names = append(names, fieldNames(field.Type, below+name+".")...)
	}
	return names
}

// firstLevel reads the names of a block {a, b: {c}, d|null} without those inside.
func firstLevel(block string) []string {
	depth, flat := 0, ""
	for _, sign := range block {
		switch sign {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
			if depth == 0 {
				return names(flat)
			}
		default:
			if depth == 1 {
				flat += string(sign)
			}
		}
	}
	return names(flat)
}

var fieldOfContract = regexp.MustCompile(`^[a-z_]+`)

func names(flat string) []string {
	var found []string
	for _, part := range strings.Split(flat, ",") {
		if name := fieldOfContract.FindString(strings.TrimSpace(part)); name != "" {
			found = append(found, name)
		}
	}
	return found
}

// FR-034, D15: nothing is rounded, and 59.9% is not a 60% that failed.
func TestPointsAtTheBorderOfEveryPassMark(t *testing.T) {
	for passPct := 1; passPct <= 100; passPct++ {
		for _, total := range []int{1, 3, 7, 15, 99, 100, 101, 997, 10_000} {
			least := PointsToPass(passPct, total)
			if !Passes(least, total, passPct) || Passes(least-1, total, passPct) {
				t.Fatalf("%d%% of %d: %d points are the least that pass", passPct, total, least)
			}
			for _, points := range []int{least - 1, least} {
				if shown := Percent(points, total); shown >= passPct != Passes(points, total, passPct) {
					t.Fatalf("%d of %d shows %d%% beside a pass mark of %d%%", points, total, shown, passPct)
				}
			}
		}
	}
	for _, shown := range []struct{ points, total, percent int }{{9, 15, 60}, {599, 1000, 59}, {2, 3, 66}, {0, 7, 0}, {7, 7, 100}} {
		if got := Percent(shown.points, shown.total); got != shown.percent {
			t.Errorf("%d of %d is %d%%, not %d%%", shown.points, shown.total, got, shown.percent)
		}
	}
}

// tried makes attempts: r runs, w waits, b waits again after its release was
// taken back, p passed, f failed.
func tried(states string) tries {
	var all tries
	for i, state := range states {
		one := try{ID: testID(i + 1), number: i + 1, auto: optional(3), essays: optional(0), total: 10, submittedAt: optional(time.Time{}), status: statusGraded, passed: optional(state == 'p')}
		switch state {
		case 'r':
			one.status, one.auto, one.essays, one.passed, one.submittedAt = statusRunning, nil, nil, nil, nil
		case 'w', 'b':
			one.status, one.essays, one.passed, one.reopened = statusWaiting, nil, nil, state == 'b'
		case 'p':
			one.auto = optional(7)
		}
		all = append(all, one)
	}
	return all
}

// FR-036, BR-E9, research R12: who sees the right answers of a graded attempt.
func TestWhoSeesTheRightAnswers(t *testing.T) {
	three := optional(3)
	for _, one := range []struct {
		states string
		most   *int
		reveal string
		open   bool
		after  string
	}{
		{"f", three, RevealFinal, false, AfterPassOrLast},
		{"ff", three, RevealFinal, false, AfterPassOrLast},
		{"fff", three, RevealFinal, true, ""},
		{"p", three, RevealFinal, true, ""},
		{"fp", three, RevealFinal, true, ""},
		{"f", three, RevealEach, true, ""},
		// While the last attempt runs none is left, and it has the same questions.
		{"ffr", three, RevealFinal, false, AfterRunning},
		{"fr", three, RevealFinal, false, AfterRunning},
		{"fr", three, RevealEach, false, AfterRunning},
		// Taken after passing cannot happen; if it does, it is closed as well.
		{"pr", three, RevealEach, false, AfterRunning},
		// The last one waits: nobody can use the answers any more.
		{"ffw", three, RevealFinal, true, ""},
		{"fw", three, RevealFinal, false, AfterPassOrLast},
		// Passed, and that result was taken back.
		{"fb", three, RevealFinal, false, AfterPassOrLast},
		// An admin raised the number later: closed again.
		{"fff", optional(4), RevealFinal, false, AfterPassOrLast},
		// An admin lowered it below what was used.
		{"ff", optional(1), RevealFinal, true, ""},
		// A closed exam without a number may open again.
		{"ff", nil, RevealFinal, false, AfterPassOrLast},
	} {
		// Closing an exam, or taking its series away, opens nothing.
		for _, public := range []bool{true, false} {
			open, after := tried(one.states).answersOpen(terms{open: public, maxAttempts: one.most, reveal: one.reveal})
			if open != one.open || after != one.after {
				t.Errorf("%s of %v, %s, open %v: %v %q, want %v %q", one.states, one.most, one.reveal, public, open, after, one.open, one.after)
			}
		}
	}
}

func TestWhereAStudentStands(t *testing.T) {
	for _, one := range []struct {
		states string
		open   bool
		want   string
		left   int
	}{
		{"", true, StandingOpen, 3}, {"", false, StandingClosed, 3},
		{"r", true, StandingRunning, 2}, {"r", false, StandingRunning, 2},
		{"w", true, StandingWaiting, 2}, {"w", false, StandingWaiting, 2}, {"b", true, StandingWaiting, 2},
		{"f", true, StandingOpen, 2}, {"f", false, StandingClosed, 2},
		{"fp", true, StandingPassed, 1}, {"p", false, StandingPassed, 2},
		{"fff", true, StandingNoAttempts, 0}, {"ffff", true, StandingNoAttempts, 0}, {"ffw", true, StandingWaiting, 0},
	} {
		got := tried(one.states).standing(terms{open: one.open, maxAttempts: optional(3), reveal: RevealFinal})
		if got.State != one.want || got.AttemptsLeft != one.left || got.AttemptsUsed != len(one.states) || (got.Running != nil) != (one.want == StandingRunning) {
			t.Errorf("%q, open %v: %+v, want %s with %d left", one.states, one.open, got, one.want, one.left)
		}
	}
	if got := tried("f").standing(terms{open: false, reveal: RevealFinal}); got.State != StandingClosed || got.AttemptsLeft != 0 {
		t.Errorf("a closed exam without a number of attempts: %+v", got)
	}
}

// FR-034: the best graded attempt counts, over versions with other totals.
func TestTheBestAttempt(t *testing.T) {
	graded := func(points, total int, passed bool) try {
		return try{ID: testID(points*1000 + total), status: statusGraded, auto: &points, essays: optional(0), total: total, passed: &passed}
	}
	for name, one := range map[string]struct {
		all  tries
		want *Best
	}{
		"none":                        {nil, nil},
		"one that waits is no result": {tried("w"), nil},
		"the larger part":             {tries{graded(5, 10, false), graded(11, 20, false), graded(6, 12, false)}, &Best{testID(11020), 11, 20, 55, false}},
		// 6 of 10 passed, when the mark was 60%. Later it was 70%.
		"passed before not passed": {tries{graded(6, 10, true), graded(13, 20, false)}, &Best{testID(6010), 6, 10, 60, true}},
		"the first of two equal":   {tries{graded(5, 10, false), graded(10, 20, false)}, &Best{testID(5010), 5, 10, 50, false}},
	} {
		if got := one.all.best(); !reflect.DeepEqual(got, one.want) {
			t.Errorf("%s: %+v, want %+v", name, got, one.want)
		}
	}
}

// FR-033: an order has every question and every option once; the essays come last
// in the admin's order, and «صح» stays before «خطأ», which has no options here.
func TestTheOrderOfAnAttempt(t *testing.T) {
	document := Content{Questions: []Question{essay(1, 5), choice(2), trueFalse(3), choice(4), essay(5, 3), choice(6)}}
	plain := (&attempt{document: document, order: orderOf(document, false)}).inOrder()
	if !reflect.DeepEqual(plain, document.Questions) {
		t.Errorf("without mixing the order is %v", plain)
	}
	orders, options := map[string]bool{}, map[string]bool{}
	for range 200 {
		order := orderOf(document, true)
		mixed := (&attempt{document: document, order: order}).inOrder()
		if len(mixed) != 6 || mixed[4].ID != testID(1) || mixed[5].ID != testID(5) {
			t.Fatalf("the essays are not last, as the admin has them: %v", order)
		}
		said := ""
		for _, question := range mixed {
			original := document.Questions[place(document.Questions, question.ID)]
			if !reflect.DeepEqual(question.Right, original.Right) || len(question.Options) != len(original.Options) {
				t.Fatalf("%s lost something: %+v", question.ID, question)
			}
			for _, option := range original.Options {
				if !slices.Contains(question.Options, option) {
					t.Fatalf("%s lost an option", question.ID)
				}
			}
			said += question.ID
			if question.ID == testID(2) {
				options[question.Options[0].ID+question.Options[1].ID] = true
			}
		}
		orders[said[:36*4]] = true
	}
	if len(orders) < 20 || len(options) != 6 {
		t.Errorf("200 mixed exams have %d orders of 24 and %d of 6 for the options", len(orders), len(options))
	}
	if !reflect.DeepEqual(document.Questions[1], choice(2)) {
		t.Error("mixing changed the version")
	}
}
