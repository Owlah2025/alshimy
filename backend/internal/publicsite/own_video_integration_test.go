//go:build integration

package publicsite

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// FR-010, FR-017, FR-025 (spec 005): what a visitor is told about our film, the
// same on the lesson, in the lists and in the small player.
func TestOurFilmInThePublicAnswers(t *testing.T) {
	s := newSite(t)
	s.category("فقه", 1)
	series := s.series("سلسلة", "فقه", "ongoing", "2026-01-01")
	s.lessons(series, 1, 4, "2026-01-01")
	put := func(number int, film string) {
		t.Helper()
		s.exec(`UPDATE items SET video_source = 'r2', youtube_video_id = NULL, video_asset_id = $2::uuid, duration_sec = NULL WHERE number = $1`, number, film)
	}
	// 1: a film with its sound. 2: beside it a sound file by hand, of three
	// minutes. 3: a small film without any sound. 4: YouTube, and a film on its way.
	both, beside, silent, coming := s.film(true, "480p", "720p"), s.film(true, "720p", "480p"), s.film(false, "480p"), s.film(true, "720p")
	put(1, both)
	put(2, beside)
	put(3, silent)
	audio, audioURL := s.file("AUDIO", "audio/mpeg", "mp3", 4000)
	s.exec(`UPDATE items SET audio_asset_id = $1::uuid, duration_sec = 180 WHERE number = 2`, audio)
	s.exec(`UPDATE items SET pending_video_asset_id = $1::uuid WHERE number = 4`, coming)

	address := func(film, file string) string { return mediaURL + filmFolder(film) + file }
	level := func(film, name string, lines int) Level { return Level{lines, address(film, name+"/playlist.m3u8")} }
	sound := func(film string) *File { return &File{address(film, "sound.mp3"), "audio/mpeg", 480000} }
	rows, err := s.store.Lessons(s.ctx, "سلسلة", LessonsQuery{Page: 1})
	s.must(err)
	for number, want := range map[int]struct {
		video   *Video
		audio   *File
		seconds int
		ours    bool
	}{
		1: {&Video{Source: "own", Film: &Film{address(both, "master.m3u8"), []Level{level(both, "720p", 720), level(both, "480p", 480)}, 60, true}}, sound(both), 60, true},
		2: {&Video{Source: "own", Film: &Film{address(beside, "master.m3u8"), []Level{level(beside, "720p", 720), level(beside, "480p", 480)}, 60, false}},
			&File{audioURL, "audio/mpeg", 4000}, 180, false},
		3: {&Video{Source: "own", Film: &Film{address(silent, "master.m3u8"), []Level{level(silent, "480p", 480)}, 60, false}}, nil, 60, false},
		4: {&Video{Source: "youtube", YouTubeID: "abcdefghijk"}, nil, 60, false},
	} {
		lesson, err := s.store.Lesson(s.ctx, "سلسلة", number)
		s.must(err)
		if !reflect.DeepEqual(lesson.Video, want.video) || !reflect.DeepEqual(lesson.Audio, want.audio) || lesson.DurationSec == nil || *lesson.DurationSec != want.seconds {
			t.Errorf("lesson %d = %+v %+v, %v seconds", number, lesson.Video, lesson.Audio, lesson.DurationSec)
		}
		row := rows.Data[number-1]
		if row.Number != number || !row.HasVideo || row.HasAudio != (want.audio != nil) || *row.DurationSec != want.seconds {
			t.Errorf("lesson %d in the list = %+v", number, row)
		}
		playback, err := s.store.Playback(s.ctx, lesson.ID)
		s.must(err)
		if !reflect.DeepEqual(playback.Audio, want.audio) || playback.SoundIsFromVideo != want.ours || *playback.DurationSec != want.seconds {
			t.Errorf("lesson %d in the small player = %+v", number, playback)
		}
	}
	card, err := s.store.Series(s.ctx, "سلسلة")
	s.must(err)
	if *card.TotalDurationSec != 60+180+60+60 {
		t.Errorf("the series lasts %d seconds", *card.TotalDurationSec)
	}

	// The names of the contract, and nothing that is not public.
	lesson, err := s.store.Lesson(s.ctx, "سلسلة", 1)
	s.must(err)
	encoded, err := json.Marshal(lesson.Video)
	s.must(err)
	folder := mediaURL + filmFolder(both)
	want := `{"source":"own","url":"` + folder + `master.m3u8","levels":[{"lines":720,"url":"` + folder + `720p/playlist.m3u8"},{"lines":480,"url":"` +
		folder + `480p/playlist.m3u8"}],"duration_sec":60,"sound_is_from_video":true}`
	if string(encoded) != want {
		t.Errorf("the film reads %s\nwant %s", encoded, want)
	}
	waiting, err := s.store.Lesson(s.ctx, "سلسلة", 4)
	s.must(err)
	encoded, err = json.Marshal(waiting)
	s.must(err)
	if text := string(encoded); strings.Contains(text, coming) || !strings.Contains(text, `"video":{"source":"youtube","youtube_id":"abcdefghijk"}`) {
		t.Errorf("a lesson with a film on its way reads %s", text)
	}
}
