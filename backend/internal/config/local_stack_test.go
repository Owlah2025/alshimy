package config_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/outbox"
)

// The key of the outbox has one length and no other, which only its cipher
// knows: with a longer one both files load, and then neither the API nor the
// worker starts.
func TestLocalOutboxKeyFitsItsCipher(t *testing.T) {
	key := regexp.MustCompile(`(?m)^\s*OUTBOX_PROTECTED_PAYLOAD_KEY[=:]\s*(\S+)$`)
	for _, file := range []string{"../../.env.example", "../../docker-compose.yml"} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := key.FindSubmatch(text)
		if found == nil {
			t.Fatalf("%s has no key for the outbox", file)
		}
		if _, err := outbox.NewWriter("dev-v1", found[1]); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
}
