package exams

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/content"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

// Why an attempt does not begin, or does not take an answer (contracts/attempts.md).
var (
	// ErrExamClosed: there is no exam that is open for this series. It says the same
	// for one that is not published, and for a series that nobody may know of.
	ErrExamClosed      = errors.New("no exam is open there")
	ErrAwaitingGrading = errors.New("an attempt waits for grading")
	ErrAlreadyPassed   = errors.New("the student has passed this exam")
	ErrNoAttemptsLeft  = errors.New("no attempt is left")
	ErrNameIncomplete  = errors.New("the name of the student is incomplete")
	// ErrSignInAgain: the session would end before the exam does.
	ErrSignInAgain = errors.New("the session ends too early for this exam")
	// ErrHeldElsewhere: another page has the attempt (FR-030).
	ErrHeldElsewhere = errors.New("another page has the attempt")
	ErrSubmitted     = errors.New("the attempt is submitted")
	// ErrNoStudent: the account is not, or no longer, that of an active student.
	ErrNoStudent = errors.New("no active student has this account")
)

// Start begins an attempt at the exam of a series, or answers with the one that
// runs: a press that is repeated makes no second one (FR-025, FR-026). It counts
// from this moment (BR-E7). The locks are taken in one order everywhere: the
// account, the exam, an attempt. sessionEnds is when the session of the caller
// ends whatever happens.
func (s *Service) Start(ctx context.Context, accountID, slug string, sessionEnds time.Time) (id string, created bool, err error) {
	for {
		id, created, err = s.start(ctx, accountID, slug, sessionEnds)
		if !errors.Is(err, errTimeIsUp) {
			return id, created, err
		}
		// The one that ran is over. It is submitted, and the question asked again.
		if _, err := s.end(ctx, id, wait); err != nil {
			return "", false, err
		}
	}
}

func (s *Service) start(ctx context.Context, accountID, slug string, sessionEnds time.Time) (id string, created bool, err error) {
	err = s.write(ctx, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `SELECT display_name FROM accounts WHERE id = $1::uuid AND role = 'STUDENT' AND status = 'ACTIVE' FOR NO KEY UPDATE`,
			accountID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoStudent
		}
		if err != nil {
			return failed("reading the student", err)
		}
		exam, err := holdOpenExam(ctx, tx, slug)
		if err != nil {
			return err
		}
		tries, err := triesOf(ctx, tx, accountID, exam.id)
		if err != nil {
			return err
		}
		now := s.now()
		if running := tries.running(); running != nil {
			id = running.ID
			if over(running.deadlineAt, now) {
				return errTimeIsUp
			}
			return nil
		}
		switch {
		case !exam.open:
			return ErrExamClosed
		case tries.waiting() != nil:
			return ErrAwaitingGrading
		case tries.passed():
			return ErrAlreadyPassed
		case len(tries) >= exam.maxAttempts:
			return ErrNoAttemptsLeft
		case !identity.CompleteName(name):
			return ErrNameIncomplete
		}
		deadline := now.Add(time.Duration(exam.durationMin) * time.Minute)
		if sessionEnds.Before(deadline.Add(Grace)) {
			return ErrSignInAgain
		}
		created = true
		if err := tx.QueryRow(ctx, `INSERT INTO exam_attempts (exam_id, version_id, account_id, started_at, deadline_at, pass_pct, question_order)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7) RETURNING id::text`, exam.id, exam.versionID, accountID, now, deadline,
			exam.passPct, orderOf(exam.document, exam.shuffle)).Scan(&id); err != nil {
			return failed("beginning an attempt", err)
		}
		return nil
	})
	return id, created && err == nil, err
}

// opened is an exam while an attempt at it begins. Nobody publishes, closes or
// changes it in that moment.
type opened struct {
	id, versionID                     string
	open, shuffle                     bool
	durationMin, maxAttempts, passPct int
	document                          Content
}

func holdOpenExam(ctx context.Context, tx pgx.Tx, slug string) (opened, error) {
	var exam opened
	err := tx.QueryRow(ctx, `SELECT id::text FROM exams WHERE series_id = (SELECT id FROM series WHERE slug = $1 AND deleted_at IS NULL) FOR SHARE`,
		slug).Scan(&exam.id)
	if err == nil {
		// After the lock, so that what somebody published before it is seen.
		var versionID *string
		var durationMin, maxAttempts *int
		var document *Content
		err = tx.QueryRow(ctx, `
			SELECT COALESCE(p.open, false), e.shuffle, e.duration_min, e.max_attempts, e.pass_pct, v.id::text, v.content
			  FROM exams e LEFT JOIN public_exams p ON p.series_id = e.series_id LEFT JOIN exam_versions v ON v.id = e.published_version_id
			 WHERE e.id = $1::uuid`, exam.id).Scan(&exam.open, &exam.shuffle, &durationMin, &maxAttempts, &exam.passPct, &versionID, &document)
		if err == nil && exam.open {
			exam.durationMin, exam.maxAttempts, exam.versionID, exam.document = *durationMin, *maxAttempts, *versionID, *document
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return opened{}, ErrExamClosed
	}
	if err != nil {
		return opened{}, failed("reading an exam", err)
	}
	return exam, nil
}

// orderOf is the order of one attempt. When it is mixed, the questions with a
// right answer come first in a random order, and the essays after them in the
// admin's. «صح» stays before «خطأ» (FR-033, research R12).
func orderOf(document Content, shuffle bool) []placed {
	var first, essays []placed
	for _, question := range document.Questions {
		one := placed{ID: question.ID}
		for _, option := range question.Options {
			one.Options = append(one.Options, option.ID)
		}
		if question.Kind == KindEssay && shuffle {
			essays = append(essays, one)
			continue
		}
		if shuffle {
			rand.Shuffle(len(one.Options), func(i, j int) { one.Options[i], one.Options[j] = one.Options[j], one.Options[i] })
		}
		first = append(first, one)
	}
	if shuffle {
		rand.Shuffle(len(first), func(i, j int) { first[i], first[j] = first[j], first[i] })
	}
	return append(first, essays...)
}

// ofStudent does something under the lock of one attempt of this student. An
// attempt whose time is over is submitted first. Another student's attempt is
// not found, like one that never was.
func (s *Service) ofStudent(ctx context.Context, accountID, id string, do func(tx pgx.Tx, a *attempt) error) error {
	if !known(id) {
		return content.ErrNotFound
	}
	for {
		err := s.write(ctx, func(tx pgx.Tx) error {
			a, err := holdAttempt(ctx, tx, `a.id = $1::uuid AND a.account_id = $2::uuid FOR UPDATE OF a`, id, accountID)
			if errors.Is(err, pgx.ErrNoRows) {
				return content.ErrNotFound
			}
			if err != nil {
				return err
			}
			if a.status == statusRunning && over(a.deadlineAt, s.now()) {
				return errTimeIsUp
			}
			return do(tx, a)
		})
		if !errors.Is(err, errTimeIsUp) {
			return err
		}
		if _, err := s.end(ctx, id, wait); err != nil {
			return err
		}
	}
}

// Owns says whether this is an attempt of the student. The limits ask it, to count
// each attempt by itself without counting names that somebody made up.
func (s *Service) Owns(ctx context.Context, accountID, id string) (bool, error) {
	if !known(id) {
		return false, nil
	}
	var owns bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM exam_attempts WHERE id = $1::uuid AND account_id = $2::uuid)`, id, accountID).Scan(&owns); err != nil {
		return false, failed("looking for an attempt", err)
	}
	return owns, nil
}

// Open gives a running attempt to the page that asks: from now on only this one
// can store answers (FR-030). When nobody held the attempt since the page that asks
// was loaded, what that page still knows is newer than what is stored; else it is
// older (contracts/attempts.md, "Taking over").
func (s *Service) Open(ctx context.Context, accountID, id string, page Page) (Paper, error) {
	var paper Paper
	err := s.ofStudent(ctx, accountID, id, func(tx pgx.Tx, a *attempt) error {
		if a.status != statusRunning {
			return ErrSubmitted
		}
		continues, holder := page.holds(a), uuid.NewString()
		if continues {
			holder = *page.As
		}
		if _, err := tx.Exec(ctx, `UPDATE exam_attempts SET holder = $2::uuid WHERE id = $1::uuid`, a.id, holder); err != nil {
			return failed("taking an attempt", err)
		}
		answers, err := answersOf(ctx, tx, a.id)
		if err != nil {
			return err
		}
		series, err := seriesOf(ctx, tx, a.id)
		if err != nil {
			return err
		}
		paper = paperOf(a, series, answers, s.now())
		paper.Holder, paper.Continues = holder, continues
		return nil
	})
	return paper, err
}

// Page is a page that was loaded again: the holder it had, and the one it wants to
// have now. The page names the new one itself, so it can ask once more when the
// first answer got lost: then the attempt has that holder already, and only this
// page can know it. A page that has nothing to continue sends neither.
type Page struct {
	After *string `json:"after"`
	As    *string `json:"as"`
}

func (p Page) holds(a *attempt) bool {
	return p.After != nil && p.As != nil && known(*p.As) && (a.heldBy(*p.After) || a.heldBy(*p.As))
}

// Answer is what a student gives to one question. An empty text, or nothing,
// takes the answer back.
type Answer struct {
	Question string  `json:"question"`
	Choice   *string `json:"choice"`
	Essay    *string `json:"essay"`
}

// Sheet is what the page sends: the answers that the server has not confirmed
// yet, under a number that rises with every request.
type Sheet struct {
	Holder  string   `json:"holder"`
	Seq     int      `json:"seq"`
	Answers []Answer `json:"answers"`
}

// Stored confirms a sheet. A page counts what it sent as stored only with it.
type Stored struct {
	Seq         int   `json:"seq"`
	RemainingMS int64 `json:"remaining_ms"`
}

// Store keeps answers (FR-028). A sheet with a number that is not above the last
// one is answered and not written: it was on its way for long, and what it says
// is old.
func (s *Service) Store(ctx context.Context, accountID, id string, sheet Sheet) (Stored, error) {
	var stored Stored
	err := s.ofStudent(ctx, accountID, id, func(tx pgx.Tx, a *attempt) error {
		if !a.heldBy(sheet.Holder) {
			return ErrHeldElsewhere
		}
		if a.status != statusRunning {
			return ErrSubmitted
		}
		if _, err := s.keepSheet(ctx, tx, a, sheet); err != nil {
			return err
		}
		stored = Stored{Seq: a.seq, RemainingMS: remaining(a.deadlineAt, s.now())}
		return nil
	})
	return stored, err
}

// Submit stores the last answers and ends the attempt (FR-031). Repeated, it
// changes nothing. A sheet that is older than what is stored ends nothing either:
// its student went on after it. The attempt as it is now says which of the two.
func (s *Service) Submit(ctx context.Context, accountID, id string, sheet Sheet) (any, error) {
	err := s.ofStudent(ctx, accountID, id, func(tx pgx.Tx, a *attempt) error {
		if a.status != statusRunning {
			return nil
		}
		if !a.heldBy(sheet.Holder) {
			return ErrHeldElsewhere
		}
		newest, err := s.keepSheet(ctx, tx, a, sheet)
		if err != nil || !newest {
			return err
		}
		return s.finish(ctx, tx, a, byStudent)
	})
	if err != nil {
		return nil, err
	}
	return s.Attempt(ctx, accountID, id)
}

func (a *attempt) heldBy(holder string) bool {
	id, err := uuid.Parse(holder)
	return err == nil && a.holder != nil && *a.holder == id.String()
}

// keepSheet writes the answers of a sheet, all or none, and says whether the
// sheet is newer than what was stored.
func (s *Service) keepSheet(ctx context.Context, tx pgx.Tx, a *attempt, sheet Sheet) (bool, error) {
	if sheet.Seq < 1 || sheet.Seq > math.MaxInt32 {
		return false, refused("seq", content.CodeInvalid)
	}
	if sheet.Seq <= a.seq {
		return false, nil
	}
	var questions, emptied []string
	var choices, essays []*string
	seen := map[string]bool{}
	for _, answer := range sheet.Answers {
		at := place(a.document.Questions, answer.Question)
		if at < 0 || seen[answer.Question] {
			return false, refused("answers", content.CodeInvalid)
		}
		seen[answer.Question] = true
		answer, err := answer.checked(a.document.Questions[at])
		if err != nil {
			return false, err
		}
		if answer.Choice == nil && answer.Essay == nil {
			emptied = append(emptied, answer.Question)
			continue
		}
		questions, choices, essays = append(questions, answer.Question), append(choices, answer.Choice), append(essays, answer.Essay)
	}
	if len(questions) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO attempt_answers (attempt_id, question_id, choice, essay)
			SELECT $1::uuid, question, choice, essay FROM unnest($2::uuid[], $3::text[], $4::text[]) AS answer (question, choice, essay)
			ON CONFLICT (attempt_id, question_id) DO UPDATE SET choice = EXCLUDED.choice, essay = EXCLUDED.essay`, a.id, questions, choices, essays); err != nil {
			return false, failed("storing answers", err)
		}
	}
	if len(emptied) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM attempt_answers WHERE attempt_id = $1::uuid AND question_id = ANY($2::uuid[])`, a.id, emptied); err != nil {
			return false, failed("taking answers back", err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE exam_attempts SET saved_seq = $2, saved_at = $3 WHERE id = $1::uuid`, a.id, sheet.Seq, s.now()); err != nil {
		return false, failed("storing answers", err)
	}
	a.seq = sheet.Seq
	return true, nil
}

// checked is the answer as it is stored: a choice that the question has, or a
// text within its length.
func (answer Answer) checked(question Question) (Answer, error) {
	if answer.Choice != nil && *answer.Choice == "" {
		answer.Choice = nil
	}
	if answer.Essay != nil {
		// PostgreSQL cannot store a null. One that a keyboard or a paste put there must
		// not keep the whole text from being stored.
		text := strings.ReplaceAll(*answer.Essay, "\x00", "")
		answer.Essay = &text
		if strings.TrimSpace(text) == "" {
			answer.Essay = nil
		}
	}
	if answer.Choice != nil && !question.has(*answer.Choice) || answer.Essay != nil && question.Kind != KindEssay {
		return Answer{}, refused("answers", content.CodeInvalid)
	}
	if answer.Essay != nil && utf8.RuneCountInString(*answer.Essay) > *question.MaxLength {
		return Answer{}, refused("answers", content.CodeTooLong)
	}
	return answer, nil
}
