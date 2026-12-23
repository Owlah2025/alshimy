package live

import (
	"errors"
	"strings"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/content"
)

func TestSafeLink(t *testing.T) {
	for link, safe := range map[string]bool{
		"/":                             true,
		"/series/سلسلة-تجريبية":         true,
		"/lectures?type=x#top":          true,
		"https://example.org/a?b=c":     true,
		"":                              false,
		"series":                        false,
		"//example.org":                 false,
		"/\\example.org":                false,
		"\\\\example.org":               false,
		"/\t/example.org":               false,
		"/\n/example.org":               false,
		"/a b":                          false,
		"/a b":                          false,
		"/a\x00b":                       false,
		"http://example.org/":           false,
		"HTTPS://example.org/":          false,
		"https://":                      false,
		"https://localhost":             false,
		"https://user@example.org/":     false,
		"https://example.org /":         false,
		"javascript:alert(1)":           false,
		"JavaScript://example.org/%0a1": false,
		"data:text/html,x":              false,
		"mailto:a@example.org":          false,
	} {
		if got := safeLink(link); got != safe {
			t.Errorf("safeLink(%q) = %v", link, got)
		}
	}
}

func TestPromoInput(t *testing.T) {
	some := content.Some[string]
	good := PromoInput{Title: some(" درس تجريبي "), Link: some("/series"), StartsOn: some("2026-12-01"), EndsOn: some("2026-12-01")}
	promo, err := good.over(Promo{})
	if err != nil || promo.Title != "درس تجريبي" || promo.ButtonLabel != "" {
		t.Fatalf("a good announcement: %+v, %v", promo, err)
	}
	for name, test := range map[string]struct {
		change      func(*PromoInput)
		field, code string
	}{
		"no title":       {func(in *PromoInput) { in.Title = some("  ") }, "title", content.CodeRequired},
		"long title":     {func(in *PromoInput) { in.Title = some(strings.Repeat("د", 121)) }, "title", content.CodeTooLong},
		"broken title":   {func(in *PromoInput) { in.Title = some("a\x00") }, "title", content.CodeInvalid},
		"long line":      {func(in *PromoInput) { in.Subtitle = some(strings.Repeat("د", 301)) }, "subtitle", content.CodeTooLong},
		"long button":    {func(in *PromoInput) { in.ButtonLabel = some(strings.Repeat("د", 31)) }, "button_label", content.CodeTooLong},
		"no link":        {func(in *PromoInput) { in.Link = content.None[string]() }, "link", content.CodeRequired},
		"long link":      {func(in *PromoInput) { in.Link = some("/" + strings.Repeat("a", 500)) }, "link", content.CodeTooLong},
		"unsafe link":    {func(in *PromoInput) { in.Link = some("//example.org") }, "link", CodeUnsafeLink},
		"no first day":   {func(in *PromoInput) { in.StartsOn = some("") }, "starts_on", content.CodeRequired},
		"no such day":    {func(in *PromoInput) { in.EndsOn = some("2026-02-30") }, "ends_on", content.CodeInvalid},
		"another format": {func(in *PromoInput) { in.StartsOn = some("1/12/2026") }, "starts_on", content.CodeInvalid},
		"ends too early": {func(in *PromoInput) { in.EndsOn = some("2026-11-30") }, "ends_on", CodeBeforeStart},
	} {
		input := good
		test.change(&input)
		_, err := input.over(Promo{})
		var refused *content.FieldError
		if !errors.As(err, &refused) || refused.Field != test.field || refused.Code != test.code {
			t.Errorf("%s: %v, want %s: %s", name, err, test.field, test.code)
		}
	}
	// What is not sent stays.
	changed, err := PromoInput{Subtitle: some("سطر")}.over(promo)
	if err != nil || changed.Title != promo.Title || changed.Subtitle != "سطر" || changed.EndsOn != promo.EndsOn {
		t.Errorf("a partial change: %+v, %v", changed, err)
	}
}
