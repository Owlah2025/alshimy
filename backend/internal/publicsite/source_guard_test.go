package publicsite

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	hiddenTables = regexp.MustCompile(`(?i)(^|[^a-z_])(items|series|questions|answers|exams|exam_versions|exam_attempts|attempt_answers)([^a-z_]|$)`)
	attachments  = regexp.MustCompile(`(?i)(^|[^a-z_])item_attachments([^a-z_]|$)`)
	throughView  = regexp.MustCompile(`(?i)(^|[^a-z_])public_items([^a-z_]|$)`)
)

// badLiterals returns the string literals of a Go file that name a content table
// instead of its view. Field tags and import paths are not SQL.
func badLiterals(t *testing.T, name string, source any) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, source, 0)
	if err != nil {
		t.Fatal(err)
	}
	notSQL := map[*ast.BasicLit]bool{}
	var bad []string
	ast.Inspect(file, func(node ast.Node) bool {
		switch v := node.(type) {
		case *ast.Field:
			notSQL[v.Tag] = true
		case *ast.ImportSpec:
			notSQL[v.Path] = true
		case *ast.BasicLit:
			if v.Kind != token.STRING || notSQL[v] {
				return true
			}
			text, err := strconv.Unquote(v.Value)
			if err != nil {
				t.Fatal(err)
			}
			if hiddenTables.MatchString(text) || (attachments.MatchString(text) && !throughView.MatchString(text)) {
				bad = append(bad, text)
			}
		}
		return true
	})
	return bad
}

// The tables items, series and item_attachments hold drafts, hidden and deleted
// records, questions and answers hold who asked and what is private, and the four
// tables of the exams hold right answers and what students wrote. This
// package may name only the views (research R1), in any string it
// has, so a query built from pieces is caught as well.
func TestSourceReadsContentOnlyThroughTheViews(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		read++
		for _, text := range badLiterals(t, entry.Name(), nil) {
			t.Errorf("%s names a content table instead of its view: %q", entry.Name(), text)
		}
	}
	if read < 2 {
		t.Fatalf("read only %d files; the guard would prove nothing", read)
	}
}

func TestSourceGuardSeesTheTables(t *testing.T) {
	for literal, refused := range map[string]bool{
		"`SELECT title FROM items`":             true,
		"`SELECT title FROM public.series s`":   true,
		"`SELECT 1 FROM public_items i, ITEMS`": true,
		"`SELECT title\nFROM\n\titems`":         true,
		`"items"`:                               true,
		"`SELECT title FROM item_attachments`":  true,
		"`SELECT a.title FROM public_items i JOIN item_attachments a ON a.item_id = i.id`": false,
		"`SELECT series_id FROM public_items`":                                             false,
		"`SELECT s.title FROM public_series s`":                                            false,
		"`SELECT email FROM questions`":                                                    true,
		"`SELECT q.title FROM public_questions q JOIN answers a ON true`":                  true,
		"`SELECT title FROM public_questions`":                                             false,
		"`SELECT draft FROM exams`":                                                        true,
		"`SELECT v.content FROM public_exams e JOIN exam_versions v ON true`":              true,
		"`SELECT count(*) FROM exam_attempts`":                                             true,
		"`SELECT essay FROM attempt_answers`":                                              true,
		"`SELECT question_count, points FROM public_exams`":                                false,
	} {
		source := "package p\n\nimport _ \"example.com/items\"\n\ntype row struct {\n\tList string `json:\"series\"`\n}\n\nvar q = " + literal + "\n"
		if got := len(badLiterals(t, "sample.go", source)) > 0; got != refused {
			t.Errorf("%s: refused = %t, want %t", literal, got, refused)
		}
	}
}
