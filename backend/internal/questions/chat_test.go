package questions

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf16"
)

// FR-023: long answers are cut where a reader would pause, and nothing of them is
// lost.
func TestALongAnswerInPieces(t *testing.T) {
	sentence := strings.Repeat("كلمة ", 19) + "كلمة."
	paragraph := strings.TrimSpace(strings.Repeat(sentence+" ", 10))
	for name, test := range map[string]struct {
		text string
		want int
		// ends is how every piece but the last one ends.
		ends string
	}{
		"100 characters":             {strings.Repeat("ن", 100), 1, ""},
		"3,500 characters":           {strings.Repeat("ن", 3500), 1, ""},
		"3,501 without a space":      {strings.Repeat("ن", 3501), 2, "ن"},
		"10,000 without a space":     {strings.Repeat("ن", 10_000), 3, "ن"},
		"words":                      {strings.TrimSpace(strings.Repeat("كلمة ", 2000)), 3, "كلمة"},
		"sentences":                  {strings.TrimSpace(strings.Repeat(sentence+" ", 100)), 3, "كلمة."},
		"questions":                  {strings.TrimSpace(strings.Repeat(strings.Repeat("كلمة ", 19)+"كلمة؟ ", 100)), 3, "كلمة؟"},
		"lines":                      {strings.TrimSpace(strings.Repeat(strings.Repeat("كلمة ", 19)+"سطر\n", 100)), 3, "سطر"},
		"paragraphs":                 {strings.TrimSpace(strings.Repeat(paragraph+"\n\n", 10)), 4, "كلمة."},
		"a short line at the top":    {"عنوان\n\n" + strings.TrimSpace(strings.Repeat("كلمة ", 1000)), 2, "كلمة"},
		"characters of four bytes":   {strings.Repeat("🌙", 3500), 2, "🌙"},
		"white space around the end": {strings.Repeat("ن", 3499) + " \n\n " + strings.Repeat("م", 10), 2, "ن"},
	} {
		got := pieces(test.text)
		if len(got) != test.want {
			t.Errorf("%s: %d pieces, want %d", name, len(got), test.want)
		}
		bare := func(text string) string {
			return strings.Map(func(letter rune) rune {
				if unicode.IsSpace(letter) {
					return -1
				}
				return letter
			}, text)
		}
		if bare(strings.Join(got, "")) != bare(test.text) {
			t.Errorf("%s: something is missing", name)
		}
		for i, piece := range got {
			if n := len(utf16.Encode([]rune(piece))); n == 0 || n > 3500 || strings.TrimSpace(piece) != piece || strings.ContainsRune(piece, unicode.ReplacementChar) {
				t.Errorf("%s: piece %d has %d characters", name, i+1, n)
			}
			if i < len(got)-1 && !strings.HasSuffix(piece, test.ends) {
				t.Errorf("%s: piece %d ends in %q", name, i+1, piece[len(piece)-20:])
			}
		}
	}
	// A paragraph is not cut while a whole one fits.
	for _, piece := range pieces(strings.TrimSpace(strings.Repeat(paragraph+"\n\n", 10))) {
		if !strings.HasPrefix(piece, paragraph) || !strings.HasSuffix(piece, paragraph) {
			t.Error("a paragraph was cut")
		}
	}
}

func TestThePartsOfAnAnswer(t *testing.T) {
	number, at := 4, 760
	lesson := &LinkedLesson{Title: "درس تجريبي", Series: &LinkedSeries{Slug: "سلسلة"}, Number: &number, AtSec: &at}
	for name, test := range map[string]struct {
		answer bringing
		want   []part
	}{
		"a text":            {bringing{text: "[نص]"}, []part{{text: "الرد على سؤالك Q-7K3M9\n\n[نص]"}}},
		"a recording alone": {bringing{voiceSec: 9}, []part{{voice: true}}},
		"a lesson alone": {bringing{lesson: lesson}, []part{{text: "الرد على سؤالك Q-7K3M9\n\nدرس ليه علاقة بسؤالك: درس تجريبي، من الدقيقة 12:40\n" +
			"https://x.example/series/%D8%B3%D9%84%D8%B3%D9%84%D8%A9/4"}}},
		"a recording and a lesson from its beginning": {bringing{voiceSec: 9, lesson: &LinkedLesson{Title: "محاضرة", Slug: new("a")}},
			[]part{{text: "الرد على سؤالك Q-7K3M9\n\nدرس ليه علاقة بسؤالك: محاضرة\nhttps://x.example/lectures/a"}, {voice: true}}},
		"a lesson that is hidden now": {bringing{}, []part{{text: "الرد على سؤالك Q-7K3M9"}}},
	} {
		test.answer.code = "Q-7K3M9"
		got := partsOf(test.answer, "https://x.example")
		if len(got) != len(test.want) {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		for i := range got {
			if got[i] != test.want[i] {
				t.Errorf("%s: %+v", name, got[i])
			}
		}
	}
}
