package identity

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// BR-A2, FR-002. The page tells the same while somebody types, so its twin in
// lib/identity/full-name.ts reads the same table.
func TestFullName(t *testing.T) {
	raw, err := os.ReadFile("testdata/full_names.json")
	if err != nil {
		t.Fatal(err)
	}
	var table []struct{ Typed, Name, Refused string }
	if err := json.Unmarshal(raw, &table); err != nil || len(table) < 20 {
		t.Fatalf("the table has %d lines: %v", len(table), err)
	}
	for _, line := range table {
		name, err := FullName(line.Typed)
		if line.Refused == "" {
			if err != nil || name != line.Name {
				t.Errorf("%q = %q, %v, want %q", line.Typed, name, err, line.Name)
			}
			continue
		}
		var refused NameError
		if name != "" || !errors.As(err, &refused) || string(refused) != line.Refused {
			t.Errorf("%q = %q, %v, want %s", line.Typed, name, err, line.Refused)
		}
	}
}
