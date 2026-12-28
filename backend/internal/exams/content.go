package exams

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

// The three kinds of a question (BR-E5).
const (
	KindChoice    = "choice"
	KindTrueFalse = "true_false"
	KindEssay     = "essay"
)

// Content is what a version is: a document that is read, shown and graded as a
// whole (research R8). Its shape is checked here and nowhere else.
type Content struct {
	Questions []Question `json:"questions"`
}

// Question is a question as the admins have it. It holds the right answer and the
// notes, so it is never written into an answer to a student: student_view.go
// builds those field by field (research R11).
//
// A gap in a draft is an empty text, no option, or no right answer.
type Question struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	// Options of a choice.
	Options []Option `json:"options"`
	// Right is the id of an option, or "true" or "false". An essay has none.
	Right       *string `json:"right"`
	Explanation *string `json:"explanation"`
	// Points, MaxLength and Notes are of an essay. The other kinds are worth one
	// point (BR-E5).
	Points    *int    `json:"points"`
	MaxLength *int    `json:"max_length"`
	Notes     *string `json:"notes"`
}

type Option struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// MarshalJSON writes the fields of the question's own kind, as data-model.md has
// them: in the database and for the admins.
func (q Question) MarshalJSON() ([]byte, error) {
	type head struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	type answered struct {
		Right       *string `json:"right"`
		Explanation *string `json:"explanation"`
	}
	begin, answer := head{q.ID, q.Kind, q.Text}, answered{q.Right, q.Explanation}
	switch q.Kind {
	case KindEssay:
		return json.Marshal(struct {
			head
			Points    *int    `json:"points"`
			MaxLength *int    `json:"max_length"`
			Notes     *string `json:"notes"`
		}{begin, q.Points, q.MaxLength, q.Notes})
	case KindTrueFalse:
		return json.Marshal(struct {
			head
			answered
		}{begin, answer})
	default:
		options := q.Options
		if options == nil {
			options = []Option{}
		}
		return json.Marshal(struct {
			head
			Options []Option `json:"options"`
			answered
		}{begin, options, answer})
	}
}

func refused(field, code string) error { return &content.FieldError{Field: field, Code: code} }

// value is what the question is worth.
func (q Question) value() int {
	if q.Kind != KindEssay {
		return 1
	}
	if q.Points == nil {
		return 0
	}
	return *q.Points
}

func validID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

// tidy takes the edges off a text. A null and broken letters cannot be stored.
func tidy(field, text string, limit int) (string, error) {
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", refused(field, content.CodeInvalid)
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if utf8.RuneCountInString(text) > limit {
		return "", refused(field, content.CodeTooLong)
	}
	return text, nil
}

// tidyOptional is the same for a text that can be left out.
func tidyOptional(field string, text *string, limit int) (*string, error) {
	if text == nil {
		return nil, nil
	}
	kept, err := tidy(field, *text, limit)
	if err != nil || kept == "" {
		return nil, err
	}
	return &kept, nil
}

func between(field string, number *int, least, most int) error {
	switch {
	case number == nil:
		return refused(field, content.CodeRequired)
	case *number < least || *number > most:
		return refused(field, content.CodeInvalid)
	}
	return nil
}

// checked is the question as the draft keeps it. It may have gaps; what goes past
// a limit or belongs to another kind is refused.
func (q Question) checked() (Question, error) {
	if !validID(q.ID) {
		return Question{}, refused("id", content.CodeInvalid)
	}
	var err error
	if q.Text, err = tidy("text", q.Text, maxQuestionText); err != nil {
		return Question{}, err
	}
	if err := q.ofItsKind(); err != nil {
		return Question{}, err
	}
	if q.Options, err = checkedOptions(q.Options); err != nil {
		return Question{}, err
	}
	if q.Explanation, err = tidyOptional("explanation", q.Explanation, maxExplanation); err != nil {
		return Question{}, err
	}
	if q.Notes, err = tidyOptional("notes", q.Notes, maxNotes); err != nil {
		return Question{}, err
	}
	if q.Kind == KindEssay {
		if err := between("points", q.Points, MinEssayPoints, MaxEssayPoints); err != nil {
			return Question{}, err
		}
		if err := between("max_length", q.MaxLength, minEssayLength, maxEssayLength); err != nil {
			return Question{}, err
		}
	}
	if q.Right != nil && !q.has(*q.Right) {
		return Question{}, refused("right", content.CodeInvalid)
	}
	return q, nil
}

// ofItsKind refuses what another kind has.
func (q Question) ofItsKind() error {
	foreign := map[string]bool{}
	switch q.Kind {
	case KindChoice, KindTrueFalse:
		foreign["points"], foreign["max_length"], foreign["notes"] = q.Points != nil, q.MaxLength != nil, q.Notes != nil
		foreign["options"] = q.Kind == KindTrueFalse && len(q.Options) > 0
	case KindEssay:
		foreign["options"], foreign["right"], foreign["explanation"] = len(q.Options) > 0, q.Right != nil, q.Explanation != nil
	default:
		return refused("kind", content.CodeInvalid)
	}
	for _, field := range []string{"options", "right", "explanation", "points", "max_length", "notes"} {
		if foreign[field] {
			return refused(field, content.CodeInvalid)
		}
	}
	return nil
}

func checkedOptions(options []Option) ([]Option, error) {
	if len(options) > maxOptions {
		return nil, refused("options", content.CodeTooLong)
	}
	kept := slices.Clone(options)
	for i, option := range kept {
		if !validID(option.ID) || slices.ContainsFunc(kept[:i], func(before Option) bool { return before.ID == option.ID }) {
			return nil, refused("options", content.CodeInvalid)
		}
		var err error
		if kept[i].Text, err = tidy("options", option.Text, maxOptionText); err != nil {
			return nil, err
		}
	}
	return kept, nil
}

// has says whether this can be chosen as the answer of the question.
func (q Question) has(choice string) bool {
	switch q.Kind {
	case KindChoice:
		return slices.ContainsFunc(q.Options, func(option Option) bool { return option.ID == choice })
	case KindTrueFalse:
		return choice == "true" || choice == "false"
	}
	return false
}

// What an exam can miss before it is published (FR-018).
const (
	GapQuestions   = "questions"
	GapDuration    = "duration"
	GapAttempts    = "attempts"
	GapText        = "text"
	GapOptions     = "options"
	GapOptionText  = "option_text"
	GapSameOptions = "same_options"
	GapRight       = "right"
)

// Gap is one thing that is missing. Question is nil for the exam itself.
type Gap struct {
	Question *string `json:"question"`
	What     string  `json:"what"`
}

// Missing names everything that keeps an exam from being published, all at once.
func Missing(document Content, settings Settings) []Gap {
	var gaps []Gap
	for _, question := range document.Questions {
		for _, what := range question.gaps() {
			gaps = append(gaps, Gap{&question.ID, what})
		}
	}
	if len(document.Questions) == 0 {
		gaps = append(gaps, Gap{nil, GapQuestions})
	}
	if settings.DurationMin == nil {
		gaps = append(gaps, Gap{nil, GapDuration})
	}
	if settings.MaxAttempts == nil {
		gaps = append(gaps, Gap{nil, GapAttempts})
	}
	return gaps
}

func (q Question) gaps() (gaps []string) {
	if utf8.RuneCountInString(q.Text) < minQuestionText {
		gaps = append(gaps, GapText)
	}
	if q.Kind == KindChoice {
		seen := map[string]bool{}
		empty, same := false, false
		for _, option := range q.Options {
			read := norm.NFC.String(strings.Join(strings.Fields(option.Text), " "))
			empty = empty || read == ""
			same = same || read != "" && seen[read]
			seen[read] = true
		}
		if len(q.Options) < minOptions {
			gaps = append(gaps, GapOptions)
		}
		if empty {
			gaps = append(gaps, GapOptionText)
		}
		if same {
			gaps = append(gaps, GapSameOptions)
		}
	}
	if q.Kind != KindEssay && q.Right == nil {
		gaps = append(gaps, GapRight)
	}
	return gaps
}

// Change is how far a draft is from what is published (research R8).
type Change string

const (
	None Change = ""
	// Wording is texts only: the admin says whether that is a correction.
	Wording Change = "wording"
	// Structure is anything that points or a verdict could depend on.
	Structure Change = "structure"
)

// Compare says what kind of change leads from the one to the other.
func Compare(published, draft Content) Change {
	if !slices.EqualFunc(published.Questions, draft.Questions, sameStructure) {
		return Structure
	}
	if !slices.EqualFunc(published.Questions, draft.Questions, sameWording) {
		return Wording
	}
	return None
}

func sameStructure(a, b Question) bool {
	return a.ID == b.ID && a.Kind == b.Kind && same(a.Right, b.Right) && same(a.Points, b.Points) && same(a.MaxLength, b.MaxLength) &&
		slices.EqualFunc(a.Options, b.Options, func(a, b Option) bool { return a.ID == b.ID })
}

func sameWording(a, b Question) bool {
	return a.Text == b.Text && same(a.Explanation, b.Explanation) && same(a.Notes, b.Notes) && slices.Equal(a.Options, b.Options)
}

func same[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// totals is what stands beside a version in columns, for the lists.
type totals struct{ Questions, Essays, Points, EssayPoints int }

func (c Content) totals() totals {
	all := totals{Questions: len(c.Questions)}
	for _, question := range c.Questions {
		all.Points += question.value()
		if question.Kind == KindEssay {
			all.Essays++
			all.EssayPoints += question.value()
		}
	}
	return all
}
