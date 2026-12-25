//go:build integration

package media

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Recordings for the tests are tones, made by ffmpeg itself.
func drawVoice(t *testing.T, name string, length float64, more ...string) string {
	t.Helper()
	return drawFilm(t, name, arguments(drawn(tone), []string{"-t", strconv.FormatFloat(length, 'f', 3, 64)}, more)...)
}

// Chrome and Firefox write a recording to a pipe: nothing can be put in
// afterwards, so it says nowhere how long it is.
var fromChrome = []string{"-c:a", "libopus", "-b:a", "64k", "-f", "webm", "-live", "1"}

// An iPhone gives a recording in fragments.
var fromIPhone = []string{"-c:a", "aac", "-f", "mp4", "-movflags", "frag_keyframe+empty_moov+default_base_moof", "-frag_duration", "1000000"}

func (s *studio) speak(t *testing.T, path string) (Recording, error) {
	t.Helper()
	return s.MakeVoice(context.Background(), s.film(fileBytes(t, path)))
}

// heard writes one of the two files of a recording to the disk.
func (s *studio) heard(t *testing.T, made Recording, name string) string {
	t.Helper()
	content, ok := s.files.PrivateFile(made.Folder + name)
	if !ok {
		t.Fatalf("there is no %s", made.Folder+name)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRealRecordings(t *testing.T) {
	voice := func(name string, length float64, more ...string) func(*testing.T) string {
		return func(t *testing.T) string { return drawVoice(t, name, length, more...) }
	}
	for name, tc := range map[string]struct {
		draw   func(*testing.T) string
		length int
	}{
		"Chrome, without a length":      {voice("chrome.webm", 5, fromChrome...), 5},
		"an iPhone, in fragments":       {voice("iphone.mp4", 5, fromIPhone...), 5},
		"a voice memo":                  {voice("memo.m4a", 5, "-c:a", "aac", "-f", "ipod"), 5},
		"a voice memo without loss":     {voice("lossless.m4a", 5, "-c:a", "alac", "-f", "ipod"), 5},
		"WhatsApp":                      {voice("whatsapp.ogg", 5, "-c:a", "libopus", "-b:a", "16k", "-ar", "16000"), 5},
		"an MP3":                        {voice("song.mp3", 5, "-c:a", "libmp3lame"), 5},
		"two channels at 44.1 kHz":      {voice("stereo.mp3", 5, "-c:a", "libmp3lame", "-ac", "2", "-ar", "44100"), 5},
		"two channels at 44.1 kHz, M4A": {voice("stereo.m4a", 5, "-c:a", "aac", "-ac", "2", "-ar", "44100"), 5},
		"an MP3 with a picture": {func(t *testing.T) string {
			cover := drawFilm(t, "cover.png", arguments(drawn("color=red:size=64x64"), []string{"-frames:v", "1"})...)
			return drawFilm(t, "cover.mp3", "-i", drawVoice(t, "plain.mp3", 5, "-c:a", "libmp3lame"), "-i", cover,
				"-map", "0", "-map", "1", "-c", "copy", "-id3v2_version", "3", "-disposition:v:0", "attached_pic")
		}, 5},
		"599 seconds": {voice("long.webm", 599, fromChrome...), 599},
		// Somebody who stops at ten minutes is a little late.
		"602 seconds": {voice("late.webm", 602, fromChrome...), 602},
		// The line broke in the middle: what arrived is a shorter recording.
		"cut off": {func(t *testing.T) string {
			whole := fileBytes(t, drawVoice(t, "whole.webm", 60, fromChrome...))
			path := filepath.Join(t.TempDir(), "cut.webm")
			if err := os.WriteFile(path, whole[:len(whole)/2], 0o600); err != nil {
				t.Fatal(err)
			}
			return path
		}, 30},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			studio := newStudio(t)
			made, err := studio.speak(t, tc.draw(t))
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(float64(made.DurationSec-tc.length)) > 1 {
				t.Errorf("it lasts %d seconds, want %d", made.DurationSec, tc.length)
			}
			for file, want := range map[string]string{voiceForBrowsers: "mp3,1", voiceForTelegram: "opus,1"} {
				path := studio.heard(t, made, file)
				if got := asked(t, "-show_entries", "stream=codec_name,channels", path); len(got) != 1 || got[0] != want {
					t.Errorf("%s is %q, want %s", file, got, want)
				}
				length, _ := strconv.ParseFloat(asked(t, "-show_entries", "format=duration", path)[0], 64)
				if math.Abs(length-float64(tc.length)) > 1 {
					t.Errorf("%s lasts %.1f seconds, want %d", file, length, tc.length)
				}
			}
			if public := studio.files.PublicFiles(); len(public) > 0 {
				t.Errorf("a private answer is in the public storage: %q", public)
			}
			prepared := slices.DeleteFunc(studio.files.PrivateFiles(), func(key string) bool { return strings.HasPrefix(key, "quarantine/") })
			if len(prepared) != 2 {
				t.Errorf("there are %q", prepared)
			}
		})
	}
}

func TestARefusedRecordingSaysWhy(t *testing.T) {
	written := func(text string) func(*testing.T) string {
		return func(t *testing.T) string {
			path := filepath.Join(t.TempDir(), "voice.m4a")
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			return path
		}
	}
	for name, tc := range map[string]struct {
		draw func(*testing.T) string
		want failureCategory
	}{
		"eleven minutes": {func(t *testing.T) string { return drawVoice(t, "long.webm", 660, fromChrome...) }, failureVoiceTooLong},
		"silence": {func(t *testing.T) string {
			return drawFilm(t, "silent.webm", arguments(drawn("anullsrc=channel_layout=mono:sample_rate=48000"), []string{"-t", "5"}, fromChrome)...)
		}, failureVoiceSilent},
		"a film": {func(t *testing.T) string { return plainFilm(t, small, 3) }, failureVoiceFormat},
		"OGG with Vorbis": {func(t *testing.T) string {
			return drawVoice(t, "vorbis.ogg", 5, "-c:a", "vorbis", "-strict", "experimental", "-ac", "2")
		}, failureVoiceFormat},
		"nothing but a head":          {func(t *testing.T) string { return drawVoice(t, "head.mp3", 0.2, "-c:a", "libmp3lame") }, failureVoiceFormat},
		"a text":                      {written("[نص رد الشيخ]"), failureVoiceFormat},
		"a list of addresses":         {written("#EXTM3U\n#EXTINF:6,\nhttp://127.0.0.1:1/secret.ts\n#EXT-X-ENDLIST\n"), failureVoiceFormat},
		"a list of files":             {written("ffconcat version 1.0\nfile '/etc/passwd'\n"), failureVoiceFormat},
		"broken after the first line": {written("\x00\x00\x00\x18ftypM4A \x00\x00\x02\x00M4A mp42isom" + strings.Repeat("x", 400)), failureVoiceFormat},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			studio := newStudio(t)
			made, err := studio.speak(t, tc.draw(t))
			var of *filmFault
			if !errors.As(err, &of) || of.category != tc.want {
				t.Fatalf("it was answered with %v and %+v, want %s", err, made, tc.want)
			}
			if files := append(studio.files.PublicFiles(), studio.files.PrivateFiles()...); len(files) != 1 {
				t.Errorf("a refused recording left %q", files)
			}
		})
	}
}

// Whoever hears an answer gets the sound and nothing that a telephone or a
// person wrote beside it (research R8).
func TestNothingWrittenInARecordingGoesOut(t *testing.T) {
	marks := []string{"secret title", "تعليق سري", "somebody", "a named track", "a named chapter"}
	for name, how := range map[string][]string{
		"written.m4a":  {"-c:a", "aac", "-f", "ipod"},
		"written.ogg":  {"-c:a", "libopus"},
		"written.mp3":  {"-c:a", "libmp3lame", "-id3v2_version", "4"},
		"written.webm": {"-c:a", "libopus"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			notes := filepath.Join(t.TempDir(), "marks.txt")
			if err := os.WriteFile(notes, []byte(";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=2000\ntitle="+marks[4]+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			path := drawFilm(t, name, arguments(drawn(tone), []string{"-i", notes, "-map_chapters", "1", "-t", "3",
				"-metadata", "title=" + marks[0], "-metadata", "comment=" + marks[1], "-metadata", "artist=" + marks[2],
				"-metadata:s:a", "title=" + marks[3], "-metadata:s:a", "handler_name=" + marks[3]}, how)...)
			original := fileBytes(t, path)
			// An OGG has one place for a title, and the name of the track takes it.
			held := slices.DeleteFunc(slices.Clone(marks), func(mark string) bool { return !bytes.Contains(original, []byte(mark)) })
			if len(held) < 4 {
				t.Fatalf("the original holds only %q, so too little is tried", held)
			}
			studio := newStudio(t)
			made, err := studio.speak(t, path)
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{voiceForBrowsers, voiceForTelegram} {
				content, _ := studio.files.PrivateFile(made.Folder + file)
				for _, mark := range marks {
					if bytes.Contains(content, []byte(mark)) {
						t.Errorf("%s holds %q", file, mark)
					}
				}
			}
		})
	}
}

// The sheikh stops, listens and sends: ten minutes of sound are ready within a
// minute, also while the server has one processor for it (SC-004).
func TestTenMinutesAreReadySoon(t *testing.T) {
	studio := newStudio(t)
	path := drawVoice(t, "ten.webm", 600, fromChrome...)
	began := time.Now()
	if _, err := studio.speak(t, path); err != nil {
		t.Fatal(err)
	}
	took := time.Since(began)
	t.Logf("ten minutes took %s", took.Round(100*time.Millisecond))
	if took > time.Minute {
		t.Errorf("ten minutes took %s", took)
	}
}

// ffmpeg knows how to open an address. Nothing here lets it.
func TestARecordingIsReadWithoutTheRestOfTheMachine(t *testing.T) {
	for _, args := range [][]string{lookAtVoice("ogg"), voiceArguments(voice{reader: "ogg", sound: 0})} {
		input := slices.Index(args, "-i")
		before := strings.Join(args[:max(input, 0)], " ") + " "
		for _, want := range []string{"-protocol_whitelist file ", "-f ogg "} {
			if !strings.Contains(before, want) {
				t.Errorf("%q does not stand before the input of %q", want, args)
			}
		}
	}
	made := voiceArguments(voice{reader: "matroska", sound: 0})
	if !strings.Contains(strings.Join(made[:slices.Index(made, "-i")], " "), "-codec_whitelist "+voiceDecoders+" ") {
		t.Errorf("any decoder may be opened: %q", made)
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Fatal(err)
	}
}
