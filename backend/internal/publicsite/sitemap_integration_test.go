//go:build integration

package publicsite

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

// FR-034: the site map has the pages that a visitor can find, and no other.
func TestSitemapListsWhatTheListsShow(t *testing.T) {
	s := newSite(t)
	s.category("عقيدة", 1)
	s.category("فقه", 2)
	tawhid := s.series("شرح كتاب التوحيد", "عقيدة", "ongoing", "2026-01-01")
	s.lessons(tawhid, 0, 1, "2026-01-01")
	// Its own link opens, but no list shows it, and no علم is there because of it.
	s.series("سلسلة بلا دروس", "فقه", "ongoing", "2026-01-01")
	s.exec(`INSERT INTO item_types (name, slug) VALUES ('خطبة الاختبار', 'test-sermon')`)
	s.lecture("فضل العشر", "test-sermon", "عقيدة", "2026-01-01")
	s.exec(`UPDATE series SET updated_at = '2026-02-01Z'`)
	s.exec(`UPDATE items SET updated_at = '2026-01-01Z'`)
	s.exec(`UPDATE items SET updated_at = '2026-03-01Z' WHERE number = 1`)

	list := func() []string {
		pages, err := s.store.Sitemap(s.ctx)
		s.must(err)
		var said []string
		for _, page := range pages {
			line := page.UpdatedAt.UTC().Format(time.DateOnly)
			for _, part := range []any{page.Category, page.Page.SeriesSlug, page.Page.Number, page.Page.Slug} {
				switch v := part.(type) {
				case *string:
					if v != nil {
						line += " " + *v
					}
				case *int:
					if v != nil {
						line += fmt.Sprintf(" %d", *v)
					}
				}
			}
			said = append(said, line)
		}
		return said
	}
	want := []string{
		"2026-03-01 عقيدة",
		"2026-03-01 شرح-كتاب-التوحيد",
		"2026-02-01 شرح-كتاب-التوحيد 0",
		"2026-03-01 شرح-كتاب-التوحيد 1",
		"2026-01-01 فضل-العشر",
	}
	if got := list(); !reflect.DeepEqual(got, want) {
		t.Fatalf("site map = %q\nwant %q", got, want)
	}

	s.exec(`UPDATE series SET state = 'hidden', hidden_reason = 'manual'`)
	want = []string{"2026-01-01 عقيدة", "2026-01-01 فضل-العشر"}
	if got := list(); !reflect.DeepEqual(got, want) {
		t.Fatalf("after its series is hidden, site map = %q\nwant %q", got, want)
	}
}
