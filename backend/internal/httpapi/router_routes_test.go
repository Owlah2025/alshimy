package httpapi

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/auth"
)

// frozenRoutes reads the route list frozen in
// specs/001-foundation-shell/contracts/http-api.md.
func frozenRoutes(t *testing.T) []string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(file), "../../../specs/001-foundation-shell/contracts/http-api.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the frozen route list: %v", err)
	}
	text := string(raw)
	begin := strings.Index(text, "<!-- routes:begin -->")
	end := strings.Index(text, "<!-- routes:end -->")
	if begin < 0 || end < begin {
		t.Fatal("http-api.md has no routes:begin/routes:end block")
	}
	var routes []string
	for _, line := range strings.Split(text[begin:end], "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "<!--") || strings.HasPrefix(line, "```") {
			continue
		}
		routes = append(routes, line)
	}
	sort.Strings(routes)
	return routes
}

func TestRegisteredRoutesEqualTheFrozenContract(t *testing.T) {
	want := frozenRoutes(t)
	if len(want) == 0 {
		t.Fatal("the frozen route list is empty; this test would pass vacuously")
	}
	router, _ := authzRouter(t, fixedPrincipals{})
	var got []string
	for _, route := range router.Routes() {
		got = append(got, route.Method+" "+route.Path)
	}
	sort.Strings(got)

	wanted := make(map[string]bool, len(want))
	for _, route := range want {
		wanted[route] = true
	}
	registered := make(map[string]bool, len(got))
	for _, route := range got {
		registered[route] = true
		if !wanted[route] {
			t.Errorf("router registers %q, which the frozen contract does not list", route)
		}
	}
	for _, route := range want {
		if !registered[route] {
			t.Errorf("the frozen contract lists %q, which the router does not register", route)
		}
	}
	// Under another name such a route would keep the session of an abandoned page alive.
	for _, route := range auth.AskedByItself {
		if !registered["GET "+route] {
			t.Errorf("auth.AskedByItself has %q, which the router does not register", route)
		}
	}
}
