package config

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

// The example file is what a new developer copies to start the stack, so it
// has to load as it is written: no retired keys, no values the parser refuses.
func TestEnvExampleLoadsInDevelopment(t *testing.T) {
	f, err := os.Open("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("line %q is not KEY=value", line)
		}
		t.Setenv(key, value)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf(".env.example does not load: %v", err)
	}
	if cfg.Site().Name() == "" {
		t.Fatal("the example leaves the site name empty")
	}
}
