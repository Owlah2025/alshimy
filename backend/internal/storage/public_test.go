package storage

import (
	"mime"
	"strings"
	"testing"
)

// FR-023: the name a visitor saves an MP3 under.
func TestAudioDisposition(t *testing.T) {
	for name, test := range map[string]struct{ filename, want string }{
		"latin":                 {"lesson 03.mp3", "lesson 03.mp3"},
		"arabic":                {"الدرس الثالث.mp3", "الدرس الثالث.mp3"},
		"no name":               {"", "lesson.mp3"},
		"nothing but an ending": {".mp3", "lesson.mp3"},
		"no ending":             {"الدرس", "الدرس.mp3"},
		"a capital ending":      {"Lesson.MP3", "Lesson.mp3"},
		"another ending":        {"lesson.exe", "lesson.exe.mp3"},
		"quotes":                {`a"b'c.mp3`, "abc.mp3"},
		"slashes":               {`../..\x/y.mp3`, "xy.mp3"},
		"control characters":    {"a\r\nSet-Cookie: x\x00\u0085.mp3", "aSet-Cookie: x.mp3"},
		"direction marks":       {"‏الدرس‮3pm.mp3", "الدرس3pm.mp3"},
		"broken text":           {"a\xffb.mp3", "ab.mp3"},
		"a long name":           {strings.Repeat("د", 400) + ".mp3", strings.Repeat("د", 150) + ".mp3"},
	} {
		t.Run(name, func(t *testing.T) {
			header := audioDisposition(test.filename)
			for _, r := range header {
				if r < 0x20 || r > 0x7e {
					t.Fatalf("header holds %q: %s", r, header)
				}
			}
			kind, parameters, err := mime.ParseMediaType(header)
			if err != nil {
				t.Fatalf("%v: %s", err, header)
			}
			if kind != "attachment" || parameters["filename"] != test.want {
				t.Errorf("%s saves %q, want %q", kind, parameters["filename"], test.want)
			}
			if !strings.Contains(header, `filename="lesson.mp3"`) {
				t.Errorf("an old browser gets no plain name: %s", header)
			}
		})
	}
}
