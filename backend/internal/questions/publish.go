package questions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

const (
	minPublicTitle, maxPublicTitle = 5, 150
	maxPublicBody                  = 1500

	// copyingWithin is the time that a recording has to become public. A copy that no
	// question names after forgottenAfter belongs to a try that was cut off. The first
	// is much the shorter one, so that no copy is deleted while its question takes it.
	copyingWithin  = 2 * time.Minute
	forgottenAfter = 10 * time.Minute
)

var (
	// ErrAnswerPrivate refuses to publish what was sent to the asker alone (BR-N4).
	ErrAnswerPrivate = errors.New("questions: a private answer is not published")
	// ErrNotReviewed: the admin did not say that nothing in it shows who asked.
	ErrNotReviewed = errors.New("questions: the wording was not looked through")
)

// Wording is a question as everybody reads it. The answer cannot be changed for it.
type Wording struct {
	Title, Body string
	CategoryID  *string
}

func (w Wording) clean() (Wording, error) {
	var refused FieldErrors
	refuse := func(field, code string) { refused = append(refused, content.FieldError{Field: field, Code: code}) }
	kept := Wording{Title: strings.Join(strings.Fields(plainText(w.Title)), " "), Body: plainText(w.Body), CategoryID: w.CategoryID}
	switch length := utf8.RuneCountInString(kept.Title); {
	case length == 0:
		refuse("title", content.CodeRequired)
	case length < minPublicTitle:
		refuse("title", CodeTooShort)
	case length > maxPublicTitle:
		refuse("title", content.CodeTooLong)
	}
	if utf8.RuneCountInString(kept.Body) > maxPublicBody {
		refuse("body", content.CodeTooLong)
	}
	if kept.CategoryID != nil {
		if _, ok := hyphenated(*kept.CategoryID); !ok {
			refuse("category_id", content.CodeUnknown)
		}
	}
	if len(refused) > 0 {
		return Wording{}, refused
	}
	return kept, nil
}

// Publish shows an answered question to everybody, or changes the words of one
// that is shown already (FR-031, FR-032). seen are the findings that the admin
// read and lets stand; a new one refuses it.
//
// A recording gets its public copy first. The key of the copy is stored before the
// copy is made, so whatever stops this in between leaves nothing public that the
// worker does not know of (data-model.md).
func (s *Service) Publish(ctx context.Context, actor content.Actor, id string, version int, wording Wording, reviewed bool, seen []Finding) (Question, error) {
	kept, err := wording.clean()
	if err != nil {
		return Question{}, err
	}
	copied, err := s.copyForEverybody(ctx, id, version, kept, reviewed, seen)
	if err != nil {
		return Question{}, err
	}
	question, err := s.changeOne(ctx, actor, id, version, onlyAnswered, func(tx pgx.Tx, question held) error {
		return s.publish(ctx, tx, actor, question, kept, reviewed, seen, copied)
	})
	if err != nil {
		s.dropCopy(ctx, copied)
	}
	return question, err
}

// publishable refuses what may not become public. It is asked before a recording
// is copied and again when the question changes, because nothing holds the
// question in between. standing is how many findings the admin let stand.
func (s *Service) publishable(ctx context.Context, tx pgx.Tx, question held, wording Wording, reviewed bool, seen []Finding) (standing int, err error) {
	if question.answer == nil || question.answer.visibility != Publishable {
		return 0, ErrAnswerPrivate
	}
	if !reviewed {
		return 0, ErrNotReviewed
	}
	if err := checkCategory(ctx, tx, wording.CategoryID); err != nil {
		return 0, err
	}
	var name string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(name, '') FROM questions WHERE id = $1`, question.id).Scan(&name); err != nil {
		return 0, failed("reading the name", err)
	}
	found, err := findPersonal(ctx, tx, name, []Finding{
		{Where: "title", Text: wording.Title}, {Where: "body", Text: wording.Body}, {Where: "answer", Text: question.answer.text},
	})
	if err != nil {
		return 0, err
	}
	var unseen []Finding
	for _, one := range found {
		if !slices.Contains(seen, one) {
			unseen = append(unseen, one)
		}
	}
	if len(unseen) > 0 {
		return 0, &PersonalDetailsError{Findings: unseen}
	}
	return len(found), nil
}

// copyForEverybody makes the public copy of a recording, and gives its key. It is
// empty for an answer without one, and for a question that is public already: a
// changed answer is taken back first, so its copy is the right one.
func (s *Service) copyForEverybody(ctx context.Context, id string, version int, wording Wording, reviewed bool, seen []Finding) (string, error) {
	var folder, key string
	if err := s.write(ctx, func(tx pgx.Tx) error {
		question, err := hold(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := question.allows(version, onlyAnswered...); err != nil {
			return err
		}
		if _, err := s.publishable(ctx, tx, question, wording, reviewed, seen); err != nil {
			return err
		}
		if question.published || question.answer.voice == nil {
			return nil
		}
		if err := tx.QueryRow(ctx, `SELECT voice_folder FROM media_asset_versions WHERE id = $1 AND voice_folder IS NOT NULL`,
			question.answer.voice).Scan(&folder); err != nil {
			return failed("looking for a recording", err)
		}
		if key, err = newPublicKey(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO public_voice_copies (key, created_at) VALUES ($1, $2)`, key, s.now()); err != nil {
			return failed("naming a public recording", err)
		}
		return nil
	}); err != nil || key == "" {
		return "", err
	}
	within, cancel := context.WithTimeout(ctx, copyingWithin)
	defer cancel()
	if err := s.recordings.CopyAnswerToPublic(within, folder+recordingFile, key); err != nil {
		s.dropCopy(ctx, key)
		return "", failed("copying a recording", err)
	}
	return key, nil
}

func newPublicKey() (string, error) {
	var name [16]byte
	if _, err := rand.Read(name[:]); err != nil {
		return "", failed("making a public address", err)
	}
	return "answers/" + hex.EncodeToString(name[:]) + "/" + recordingFile, nil
}

// dropCopy gives a copy that no question took to the worker. When that fails too,
// the worker finds it by its age. A question can have taken it although publishing
// ended with an error: the answer of the database can get lost after it was done.
func (s *Service) dropCopy(ctx context.Context, key string) {
	if key == "" {
		return
	}
	// Whoever asked may be gone already.
	_, _ = s.db.Exec(context.WithoutCancel(ctx), `
		UPDATE public_voice_copies c SET released_at = $2
		 WHERE key = $1 AND released_at IS NULL AND NOT EXISTS (SELECT 1 FROM questions q WHERE q.public_voice_key = c.key)`, key, s.now())
}

func (s *Service) publish(ctx context.Context, tx pgx.Tx, actor content.Actor, question held, wording Wording, reviewed bool, seen []Finding, copied string) error {
	standing, err := s.publishable(ctx, tx, question, wording, reviewed, seen)
	if err != nil {
		return err
	}
	var sameWords bool
	if err := tx.QueryRow(ctx, `SELECT (public_title, public_body) IS NOT DISTINCT FROM ($2::text, $3::text) FROM questions WHERE id = $1`,
		question.id, wording.Title, wording.Body).Scan(&sameWords); err != nil {
		return failed("comparing the wording", err)
	}
	action := "QUESTION_PUBLISHED"
	switch {
	case question.published && sameWords && question.inCategory(wording.CategoryID):
		return nil
	case question.published:
		action = "QUESTION_WORDING_CHANGED"
	case (question.answer.voice != nil) != (copied != ""):
		return failed("publishing a recording", errors.New("no public copy"))
	case copied != "":
		var held int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM public_voice_copies WHERE key = $1 AND released_at IS NULL AND created_at > $2 FOR UPDATE`,
			copied, s.now().Add(-forgottenAfter/2)).Scan(&held); err != nil {
			return failed("taking a public recording", err)
		}
	}
	if err := s.update(ctx, tx, question, `
		public_title = $3, public_body = $4, category_id = $5::uuid,
		public_number = COALESCE(public_number, nextval('question_public_numbers')),
		published_at = COALESCE(published_at, $2), published_by = COALESCE(published_by, $6::uuid),
		public_voice_key = COALESCE(NULLIF($7, ''), public_voice_key)`,
		wording.Title, wording.Body, wording.CategoryID, actor.AccountID, copied); err != nil {
		return err
	}
	return s.audit(ctx, tx, actor, action, question, map[string]any{"findings_let_stand": standing})
}

// Unpublish takes a question from every page. Its number and its words stay, so it
// can come back under its address (FR-034).
func (s *Service) Unpublish(ctx context.Context, actor content.Actor, id string, version int) (Question, error) {
	return s.changeOne(ctx, actor, id, version, onlyAnswered, func(tx pgx.Tx, question held) error {
		if !question.published {
			return content.ErrStateTransition
		}
		if err := s.takeBack(ctx, tx, question); err != nil {
			return err
		}
		if err := s.update(ctx, tx, question, unpublished); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "QUESTION_UNPUBLISHED", question, nil)
	})
}

// Feature puts a published question first on the front page, or back among the
// others.
func (s *Service) Feature(ctx context.Context, actor content.Actor, id string, version int, first bool) (Question, error) {
	return s.changeOne(ctx, actor, id, version, onlyAnswered, func(tx pgx.Tx, question held) error {
		if !question.published {
			return content.ErrStateTransition
		}
		var already bool
		if err := tx.QueryRow(ctx, `SELECT featured_at IS NOT NULL FROM questions WHERE id = $1`, question.id).Scan(&already); err != nil {
			return failed("reading a question", err)
		}
		if already == first {
			return nil
		}
		if err := s.update(ctx, tx, question, `featured_at = CASE WHEN $3 THEN $2::timestamptz END`, first); err != nil {
			return err
		}
		return s.audit(ctx, tx, actor, "QUESTION_FEATURED", question, map[string]any{"featured": first})
	})
}

// PublicCopies deletes a file of the public storage and what others keep of it.
type PublicCopies interface {
	DeletePublicObject(ctx context.Context, key string) error
}

// DeletePublicCopies deletes the recordings that are public no more, and those that
// a cut try left behind (FR-034). The key of one goes only after storage and
// Cloudflare confirmed: until then the next look asks again. One that fails does
// not hold up the others.
func DeletePublicCopies(ctx context.Context, db *pgxpool.Pool, files PublicCopies, now time.Time) (int, error) {
	if _, err := db.Exec(ctx, `
		UPDATE public_voice_copies c SET released_at = $1
		 WHERE released_at IS NULL AND created_at < $2 AND NOT EXISTS (SELECT 1 FROM questions q WHERE q.public_voice_key = c.key)`,
		now, now.Add(-forgottenAfter)); err != nil {
		return 0, failed("looking for forgotten recordings", err)
	}
	rows, err := db.Query(ctx, `SELECT key FROM public_voice_copies WHERE released_at IS NOT NULL ORDER BY released_at, key`)
	if err != nil {
		return 0, failed("listing released recordings", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, failed("listing released recordings", err)
	}
	deleted := 0
	var failures []error
	for _, key := range keys {
		if err := files.DeletePublicObject(ctx, key); err != nil {
			failures = append(failures, err)
			continue
		}
		if _, err := db.Exec(ctx, `DELETE FROM public_voice_copies WHERE key = $1 AND released_at IS NOT NULL`, key); err != nil {
			failures = append(failures, failed("forgetting a public recording", err))
			continue
		}
		deleted++
	}
	return deleted, errors.Join(failures...)
}

// inCategory says whether the question is in this علم already, or in none.
func (h held) inCategory(id *string) bool {
	if id == nil || h.category == nil {
		return id == nil && h.category == nil
	}
	return strings.EqualFold(*id, h.category.String())
}

// checkCategory holds a علم that a question goes into.
func checkCategory(ctx context.Context, tx pgx.Tx, id *string) error {
	if id == nil {
		return nil
	}
	unknown := FieldErrors{{Field: "category_id", Code: content.CodeUnknown}}
	wanted, ok := hyphenated(*id)
	if !ok {
		return unknown
	}
	var held int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM categories WHERE id = $1 FOR KEY SHARE`, wanted).Scan(&held); errors.Is(err, pgx.ErrNoRows) {
		return unknown
	} else if err != nil {
		return failed("looking for the category", err)
	}
	return nil
}
