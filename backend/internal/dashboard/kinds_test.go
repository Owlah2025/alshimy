package dashboard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// withoutSentence are the kinds of the audit log that «آخر النشاط» leaves out, with
// the reason. A new kind has to be put here or into sentences.
var withoutSentence = map[string]string{
	"ADMIN_ACTIVATED":           "somebody chose a password, and an admin was added before that",
	"BOOTSTRAP_ADMIN_CREATED":   "the first day of the site",
	"PASSWORD_CHANGED":          "the account of one admin",
	"SESSIONS_REVOKED_BY_OWNER": "the account of one admin",

	"ASSET_ATTACHED":       "a step of saving a lesson",
	"ATTACHMENT_CREATED":   "a step of saving a lesson",
	"ATTACHMENT_UPDATED":   "a step of saving a lesson",
	"ATTACHMENT_DELETED":   "a step of saving a lesson",
	"ATTACHMENT_REORDERED": "a step of saving a lesson",
	"VIDEO_UPLOAD_STARTED": "VIDEO_READY says it when there is something to see",

	"MEDIA_CATALOGUE_LOADED":          "a step of a file",
	"MEDIA_OUT_OF_BAND_SCAN_RECORDED": "a step of a file",
	"MEDIA_PROCESSING_RETRIED":        "a step of a file",
	"MEDIA_PUBLISHED":                 "a step of a file",
	"MEDIA_PUBLISH_FAILED":            "a step of a file",
	"MEDIA_UPLOAD_COMPLETED":          "a step of a file",
	"MEDIA_UPLOAD_VALIDATED":          "a step of a file",
	"MEDIA_VOICE_PREPARED":            "a step of a file",

	"SERIES_SYNCED":            "the new lessons have their own sentences",
	"SERIES_SYNC_CHANGED":      "a switch",
	"SERIES_MISSING_CONFIRMED": "the hidden lessons have their own sentences",
	"LESSON_VIDEO_REVIEWED":    "a look at a mark",
	"CONTENT_PURGED":           "the deletion was said 30 days before",
	"CATEGORY_REORDERED":       "an order",
	"ITEM_TYPE_REORDERED":      "an order",
	"SCHEDULE_REORDERED":       "an order",

	"QUESTION_DRAFT_STARTED":     "the inbox says who answers now",
	"QUESTION_DRAFT_DISCARDED":   "the inbox says who answers now",
	"QUESTION_CATEGORY_CHANGED":  "a step of answering",
	"QUESTION_REOPENED":          "the question is back in the queue",
	"QUESTION_FEATURED":          "an order",
	"QUESTION_WORDING_CHANGED":   "a correction",
	"QUESTION_ANSWER_SENT_AGAIN": "the state of the delivery says it",

	"EXAM_CREATED":          "the board says exams from T058 of spec 007 on",
	"EXAM_PUBLISHED":        "the board says exams from T058 of spec 007 on",
	"EXAM_CLOSED":           "the board says exams from T058 of spec 007 on",
	"EXAM_DELETED":          "the board says exams from T058 of spec 007 on",
	"EXAM_SETTINGS_CHANGED": "a step of building an exam",
	"EXAM_QUESTION_ADDED":   "a step of building an exam",
	"EXAM_QUESTION_CHANGED": "a step of building an exam",
	"EXAM_QUESTION_REMOVED": "a step of building an exam",
	"EXAM_REORDERED":        "a step of building an exam",
	"EXAM_DRAFT_DISCARDED":  "a step of building an exam",
	"ATTEMPT_RELEASED":      "the board says exams from T058 of spec 007 on",
	"ATTEMPT_REOPENED":      "the board says exams from T058 of spec 007 on",
	"ATTEMPT_SCORED":        "a step of grading",
}

// Every kind that the code writes has a sentence or a reason for none (FR-041).
func TestEveryKindOfTheAuditLogHasASentenceOrAReason(t *testing.T) {
	written := writtenKinds(t)
	if len(written) < 60 {
		t.Fatalf("only %d kinds were found: %v", len(written), slices.Sorted(maps.Keys(written)))
	}
	for _, kind := range slices.Sorted(maps.Keys(written)) {
		_, said := sentences[kind]
		_, left := withoutSentence[kind]
		if said == left {
			t.Errorf("%s (%s) has a sentence: %v, has a reason for none: %v", kind, written[kind], said, left)
		}
	}
	for _, list := range [][]string{slices.Sorted(maps.Keys(sentences)), slices.Sorted(maps.Keys(withoutSentence))} {
		for _, kind := range list {
			if written[kind] == "" {
				t.Errorf("%s is written by nobody", kind)
			}
		}
	}
}

// How the code puts a kind together from parts.
var parts = map[string][]string{
	"item.target()":    {"LESSON", "ITEM"},
	"before.target()":  {"LESSON", "ITEM"},
	"lesson.target()":  {"LESSON", "ITEM"},
	"kind":             {"LESSON", "ITEM"},
	"target":           {"LESSON", "ITEM"},
	"v.action":         {"CATEGORY", "ITEM_TYPE"},
	"stateActions[to]": {"UNPUBLISHED", "PUBLISHED", "HIDDEN"},
	"action":           {"QUESTION_PUBLISHED", "QUESTION_WORDING_CHANGED"},
	"change":           {"EXAM_QUESTION_ADDED", "EXAM_QUESTION_CHANGED"},
}

var (
	aKind      = regexp.MustCompile(`^"[A-Z][A-Z0-9_]*"$`)
	inSQL      = regexp.MustCompile(`'([A-Z][A-Z0-9_]*)'`)
	notAKind   = []string{"SYSTEM", "IDENTITY_AND_ACCESS", "ACCOUNT", "SETTINGS", "ADMIN_ENTRY", "MEDIA_AND_ASSETS", "MEDIA_ASSET_VERSION", "CHANGE_REQUIRED", "ACTIVE"}
	kindIsItem = map[string]int{"audit": 3, "auditAttempt": 3, "appendMediaAudit": 4, "keep": 5}
)

// writtenKinds reads the program itself: each call that writes an entry, and each
// statement that does it alone. It gives the place of every kind.
func writtenKinds(t *testing.T) map[string]string {
	t.Helper()
	kinds := map[string]string{}
	files := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			add := func(expression ast.Expr) {
				for _, kind := range kindsOf(t, files, expression) {
					kinds[kind] = files.Position(expression.Pos()).String()
				}
			}
			switch node := node.(type) {
			case *ast.CallExpr:
				if at, writes := kindIsItem[calledName(node)]; writes && len(node.Args) > at {
					add(node.Args[at])
				}
			case *ast.KeyValueExpr:
				// An event that is written without a helper names its kind itself.
				if name, named := node.Key.(*ast.Ident); named && name.Name == "Action" {
					if literal, typed := node.Value.(*ast.BasicLit); typed && aKind.MatchString(literal.Value) {
						add(literal)
					}
				}
			case *ast.BasicLit:
				if node.Kind != token.STRING || !strings.Contains(node.Value, "INSERT INTO audit_events") {
					return true
				}
				for _, word := range inSQL.FindAllStringSubmatch(node.Value, -1) {
					if !slices.Contains(notAKind, word[1]) {
						kinds[word[1]] = files.Position(node.Pos()).String()
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return kinds
}

func calledName(call *ast.CallExpr) string {
	switch function := call.Fun.(type) {
	case *ast.Ident:
		return function.Name
	case *ast.SelectorExpr:
		return function.Sel.Name
	}
	return ""
}

func kindsOf(t *testing.T, files *token.FileSet, expression ast.Expr) []string {
	t.Helper()
	switch expression := expression.(type) {
	case *ast.BasicLit:
		word, err := strconv.Unquote(expression.Value)
		if err != nil {
			t.Fatal(err)
		}
		return []string{word}
	case *ast.BinaryExpr:
		var together []string
		for _, first := range kindsOf(t, files, expression.X) {
			for _, second := range kindsOf(t, files, expression.Y) {
				together = append(together, first+second)
			}
		}
		return together
	}
	known, ok := parts[written(expression)]
	if !ok {
		t.Fatalf("%s: a kind is put together in a way that this test does not know: %s", files.Position(expression.Pos()), written(expression))
	}
	return known
}

// written is a name, a field, a call or a lookup as it stands in the code.
func written(expression ast.Expr) string {
	switch expression := expression.(type) {
	case *ast.Ident:
		return expression.Name
	case *ast.SelectorExpr:
		return written(expression.X) + "." + expression.Sel.Name
	case *ast.CallExpr:
		return written(expression.Fun) + "()"
	case *ast.IndexExpr:
		return written(expression.X) + "[" + written(expression.Index) + "]"
	}
	return "something else"
}
