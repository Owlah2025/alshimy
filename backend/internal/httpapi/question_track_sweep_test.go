package httpapi

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The sweep of the private links (spec 006, FR-009, FR-010). A route that takes
// the token of one is named here, in the commit that mounts it, with what its
// answer holds when the link is right. question_track_sweep_integration_test.go
// asks every one of them with links that are none.
var trackingReads = map[string][]string{
	"/api/v1/question-track":       {`"question":"سؤال تجريبي عن الصلاة"`, `"text":"[نص رد الشيخ]"`, `"voice":{"duration_sec":108}`},
	"/api/v1/question-track/voice": {"the recorded answer"},
}

// tokenReaders are the functions of this package that read the header, by the
// name of the constant or by its text.
func tokenReaders(t *testing.T) []string {
	t.Helper()
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var readers []string
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".go") || strings.HasSuffix(file.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file.Name(), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			reads := false
			ast.Inspect(declaration, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.Ident:
					reads = reads || node.Name == "trackingTokenHeader"
				case *ast.BasicLit:
					reads = reads || strings.Contains(strings.ToLower(node.Value), "x-tracking-token")
				}
				return true
			})
			if function, ok := declaration.(*ast.FuncDecl); ok && reads {
				readers = append(readers, function.Name.Name)
			}
		}
	}
	return readers
}

// TestTheTokenOfALinkIsReadByNamedRoutes: whoever reads the header is the handler
// of a route in the list, and nothing else in this package is.
func TestTheTokenOfALinkIsReadByNamedRoutes(t *testing.T) {
	readers := tokenReaders(t)
	if len(readers) == 0 {
		t.Fatal("nothing reads the header, so this test looks in the wrong place")
	}
	r, _ := authzRouter(t, fixedPrincipals{})
	var reads, found []string
	for _, route := range r.Routes() {
		handler := strings.TrimSuffix(route.Handler[strings.LastIndexByte(route.Handler, '.')+1:], "-fm")
		if !slices.Contains(readers, handler) {
			continue
		}
		found = append(found, handler)
		if trackingReads[route.Path] == nil || route.Method != http.MethodGet {
			t.Errorf("%s %s reads the token of a private link and is not in the list of the sweep", route.Method, route.Path)
			continue
		}
		reads = append(reads, route.Path)
	}
	for _, reader := range readers {
		if !slices.Contains(found, reader) {
			t.Errorf("%s reads the token of a private link and is the handler of no route", reader)
		}
	}
	var listed []string
	for path := range trackingReads {
		listed = append(listed, path)
	}
	slices.Sort(reads)
	slices.Sort(listed)
	if !reflect.DeepEqual(reads, listed) {
		t.Errorf("the sweep has cases for %v, the token is read by %v", listed, reads)
	}
}
