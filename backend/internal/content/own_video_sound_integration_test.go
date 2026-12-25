//go:build integration

package content

import (
	"strings"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/media"
)

// wantSound: an admin reads the same about the sound of a lesson on its own page
// and in the table of its series.
func (f *filmFixture) wantSound(what, itemID, want string) Item {
	f.Helper()
	item := f.item(itemID)
	if got := value(item.Sound); got != want {
		f.Errorf("%s: the sound is %q, want %q", what, got, want)
	}
	if fromFilm := item.OwnVideo != nil && item.OwnVideo.SoundURL != nil && strings.Contains(*item.OwnVideo.SoundURL, "/"+item.OwnVideo.AssetID+"/"); want == "video" && !fromFilm {
		f.Errorf("%s: the sound has no address in the folder of its film: %+v", what, item.OwnVideo)
	}
	if (item.Audio != nil) != (want == "file") {
		f.Errorf("%s: the file by hand is %+v", what, item.Audio)
	}
	series, err := f.service.GetSeries(SeenBy(f.ctx, f.actor.AccountID), *item.SeriesID)
	f.must(err)
	for _, lesson := range series.Lessons {
		if lesson.ID == itemID && value(lesson.Sound) != want {
			f.Errorf("%s: the sound in the table is %q, want %q", what, value(lesson.Sound), want)
		}
	}
	return item
}

// FR-016 to FR-018: a sound file by hand goes before the sound of the film,
// whenever it came, and what it hid is there again when it goes.
func TestASoundFileByHandGoesBeforeTheOneOfTheFilm(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	put := func(id string, audio Optional[string]) {
		t.Helper()
		_, err := f.update(f.item(id), ItemInput{AudioAssetID: audio})
		f.must(err)
	}

	before := f.lesson(series, 1).ID
	put(before, Some(f.file("AUDIO")))
	f.film(before, false)
	f.wantSound("a file from before", before, "file")
	put(before, None[string]())
	f.wantSound("a file from before that went", before, "video")

	during := f.lesson(series, 2).ID
	sent := f.mustBegin(f.actor, during, "during")
	f.wantSound("a film on its way", during, "")
	put(during, Some(f.file("AUDIO")))
	f.arrive(sent)
	f.must(f.make(sent, maker{}))
	f.move()
	f.wantSound("a file that came meanwhile", during, "file")

	after := f.lesson(series, 3).ID
	f.film(after, false)
	first := f.wantSound("a film alone", after, "video")
	put(after, Some(f.file("AUDIO")))
	f.wantSound("a file that came later", after, "file")
	put(after, None[string]())
	f.film(after, false)
	second := f.wantSound("another film", after, "video")
	if *first.OwnVideo.SoundURL == *second.OwnVideo.SoundURL {
		t.Error("a new film has the sound of the one before it")
	}

	silent := f.lesson(series, 4).ID
	f.film(silent, true)
	f.wantSound("a film without a sound", silent, "")
	put(silent, Some(f.file("AUDIO")))
	f.wantSound("a film without a sound, beside a file", silent, "file")
}

// FR-019: a film whose sound cannot be read is refused, says why, and takes
// nothing from a lesson that visitors see.
func TestAFilmWithAnUnreadableSoundTakesNothingAway(t *testing.T) {
	f := newFilmFixture(t)
	lesson := f.withVideo(f.series("سلسلة", f.category("فقه")), 1, StateDraft)
	lesson, err := f.update(lesson, ItemInput{AudioAssetID: Some(f.file("AUDIO"))})
	f.must(err)
	lesson = f.reach(lesson, StatePublished)
	sent := f.mustBegin(f.second, lesson.ID, "unreadable")
	f.arrive(sent)
	f.exec(`UPDATE media_asset_versions SET state = 'PROCESS_FAILED', last_failure_category = 'VIDEO_SOUND' WHERE id = $1::uuid`, sent.AssetVersionID)
	f.move()
	upload := f.wantStatus(lesson.ID, media.FilmFailed)
	if reason := value(upload.Reason); reason != "SOUND" || upload.Retryable {
		t.Errorf("the reason is %q, again: %v", reason, upload.Retryable)
	}
	after := f.wantSound("beside a refused film", lesson.ID, "file")
	if after.VideoSource != "youtube" || value(after.YouTubeURL) != firstVideo || after.State != StatePublished || after.Version != lesson.Version {
		t.Errorf("a refused film changed the lesson: %+v", after)
	}
}
