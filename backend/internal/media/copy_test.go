package media

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBoundedCopyErrorKeepsValidUTF8(t *testing.T) {
	long := strings.Repeat("a", 499) + "ملف" + strings.Repeat("b", 50)
	got := boundedCopyError("  " + long + "  ")
	if !utf8.ValidString(got) || len(got) > 500 || !strings.HasPrefix(long, got) {
		t.Fatalf("bounded error = %q (len %d)", got, len(got))
	}
	if got := boundedCopyError("short\xff"); got != "short" {
		t.Fatalf("invalid bytes kept: %q", got)
	}
}
