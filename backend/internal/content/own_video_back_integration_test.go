//go:build integration

package content

import (
	"slices"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/youtube/youtubetest"
)

// inPlace puts a film of ours into a lesson and gives the lesson as it is then.
func (f *filmFixture) inPlace(itemID string, silent bool) Item {
	f.Helper()
	filmID := f.ready(f.actor, itemID, silent)
	f.move()
	return f.wantFilm(itemID, filmID)
}

func (f *filmFixture) update(item Item, input ItemInput) (Item, error) {
	f.Helper()
	return f.service.UpdateItem(f.ctx, f.actor, item.ID, item.Version, input)
}

// FR-022: another source takes our film away, with its sound, and only when the
// request names the film.
func TestAnotherSourceInsteadOfOurFilm(t *testing.T) {
	f := newFilmFixture(t)
	series := f.series("سلسلة", f.category("فقه"))
	number := 0
	for name, test := range map[string]struct {
		state State
		input ItemInput
		video string
	}{
		"the link it had":                {StatePublished, ItemInput{VideoSource: Some("youtube"), YouTubeURL: Some(firstLink)}, "testvid0001"},
		"another link":                   {StatePublished, ItemInput{VideoSource: Some("youtube"), YouTubeURL: Some("https://youtu.be/testvid0002")}, "testvid0002"},
		"no video, on a draft":           {StateDraft, ItemInput{VideoSource: Some("none")}, ""},
		"no video, with a sound by hand": {StatePublished, ItemInput{VideoSource: Some("none"), AudioAssetID: Some(f.file("AUDIO"))}, ""},
	} {
		number++
		lesson := f.inPlace(f.withVideo(series, number, test.state).ID, false)
		filmID := lesson.OwnVideo.AssetID
		other := f.item(f.lesson(series, 100+number).ID)

		unseen := test.input
		for _, named := range []Optional[string]{{}, Some(""), Some(other.ID)} {
			unseen.OwnVideoAssetID = named
			if _, err := f.update(lesson, unseen); err != ErrEditConflict {
				t.Errorf("%s, naming the film %q: %v", name, named.Value, err)
			}
		}
		if f.retired(filmID) || f.item(lesson.ID).OwnVideo == nil {
			t.Fatalf("%s: a refused change took the film away", name)
		}

		test.input.OwnVideoAssetID = Some(filmID)
		after, err := f.update(lesson, test.input)
		f.must(err)
		if after.OwnVideo != nil || after.PreviousYouTubeURL != nil || value(after.YouTubeVideoID) != test.video || after.Version != lesson.Version+1 || after.State != lesson.State {
			t.Errorf("%s: the lesson reads %+v", name, after)
		}
		wantSound := ""
		if test.input.AudioAssetID.Set {
			wantSound = "file"
		}
		if !f.retired(filmID) || value(after.Sound) != wantSound {
			t.Errorf("%s: retired %t, the sound is %q", name, f.retired(filmID), value(after.Sound))
		}
		// The film is gone, so nothing brings it back but another upload.
		_, err = f.update(after, ItemInput{VideoSource: Some("r2"), OwnVideoAssetID: Some(filmID)})
		f.wantField(err, "video_source", CodeOwnVideoNotReady)
		f.move()
		if f.item(lesson.ID).VideoSource != after.VideoSource {
			t.Errorf("%s: the film came back by itself", name)
		}
	}
}

// What is no change of the source leaves our film alone, and what is wrong is
// said before anything is taken away.
func TestAFormThatKeepsOurFilm(t *testing.T) {
	f := newFilmFixture(t)
	lesson := f.inPlace(f.withVideo(f.series("سلسلة", f.category("فقه")), 1, StatePublished).ID, false)
	filmID := lesson.OwnVideo.AssetID
	named := Some(filmID)

	saved, err := f.update(lesson, ItemInput{Title: Some("عنوان"), VideoSource: Some("r2"), OwnVideoAssetID: named})
	f.must(err)
	if saved.OwnVideo == nil || value(saved.PreviousYouTubeURL) != firstVideo || f.retired(filmID) {
		t.Fatalf("saving with the same source left %+v", saved)
	}
	_, err = f.update(saved, ItemInput{VideoSource: Some("youtube"), OwnVideoAssetID: named})
	f.wantField(err, "youtube_url", CodeRequired)
	_, err = f.update(saved, ItemInput{VideoSource: Some("youtube"), YouTubeURL: Some("https://example.com/x"), OwnVideoAssetID: named})
	f.wantField(err, "youtube_url", CodeNotYouTube)
	_, err = f.update(saved, ItemInput{VideoSource: Some("vimeo"), OwnVideoAssetID: named})
	f.wantField(err, "video_source", CodeInvalid)
	// BR-C3: visitors would be left with nothing. The sound goes with the film.
	_, err = f.update(saved, ItemInput{VideoSource: Some("none"), OwnVideoAssetID: named})
	f.want(err, ErrNoPlayableMedia)
	if f.retired(filmID) || f.wantFilm(lesson.ID, filmID).Version != saved.Version {
		t.Fatal("a refused change took the film away or moved the version")
	}
}

// A film on its way is not the video of the lesson: another source leaves it
// alone, and it takes its place when it is ready (ui-routes.md).
func TestAnotherSourceLeavesTheFilmOnItsWay(t *testing.T) {
	f := newFilmFixture(t)
	lesson := f.inPlace(f.withVideo(f.series("سلسلة", f.category("فقه")), 1, StatePublished).ID, false)
	next := f.ready(f.actor, lesson.ID, false)
	after, err := f.update(lesson, ItemInput{VideoSource: Some("youtube"), YouTubeURL: Some(firstLink), OwnVideoAssetID: Some(lesson.OwnVideo.AssetID)})
	f.must(err)
	if after.VideoUpload == nil || after.VideoUpload.AssetID != next || f.retired(next) {
		t.Fatalf("after the change the lesson waits for %+v", after.VideoUpload)
	}
	f.move()
	f.wantFilm(lesson.ID, next)
}

// syncedFilms is a synced series whose lessons can have films of ours.
type syncedFilms struct {
	*syncFixture
	films *filmFixture
}

func newSyncedFilms(t *testing.T) syncedFilms {
	t.Helper()
	f := newSyncFixture(t, youtubetest.MainPlaylist, nil)
	return syncedFilms{f, withFilms(f.fixture)}
}

// FR-023, BR-C3: a lesson with our film is one an admin has changed. Whatever
// happens to the video it had, there is no second lesson, nothing is hidden and
// no text is written over.
func TestYouTubeHasNoSayAboutALessonWithOurFilm(t *testing.T) {
	f := newSyncedFilms(t)
	synced := f.lesson(1)
	byHand := f.setState(f.byLink(25, "testnew0001").ID, StatePublished)
	old := map[string]string{synced.ID: *synced.YouTubeVideoID, byHand.ID: "testnew0001"}
	for id := range old {
		f.films.inPlace(id, false)
	}

	before := f.lessons()
	f.add("testnew0001", nil)
	f.synced()
	f.synced()
	f.wantNew(before)

	preview, err := f.service.PreviewPlaylist(f.ctx, playlistLink(f.playlist()))
	f.must(err)
	used := map[string]int{}
	for _, video := range preview.Videos {
		if video.UsedIn != nil {
			used[video.YouTubeID] = *video.UsedIn.Number
		}
	}
	if used[old[synced.ID]] != 1 || used["testnew0001"] != 25 {
		t.Errorf("the import says of the videos before: %v", used)
	}

	// Another text at YouTube, then private, then out of the playlist.
	title := "عنوان تجريبي آخر على يوتيوب"
	for _, video := range old {
		f.fakeDo(youtubetest.Command{Do: "set", Video: video, Title: &title})
	}
	f.days(2)
	f.privacy("private", old[synced.ID], old[byHand.ID])
	f.days(3)
	f.synced()
	f.synced()
	f.synced()
	f.wantNew(before)
	for id := range old {
		f.wantStatus("with our film, after its video disappeared", id, published)
		if item := f.films.item(id); item.OwnVideo == nil || item.Title == title || item.FollowsYouTube {
			t.Errorf("the lesson reads %+v", item)
		}
	}
	if unfound, err := f.service.UnfoundVideos(f.ctx); err != nil || len(unfound.Lessons) != 0 {
		t.Errorf("asked about %+v, %v", unfound, err)
	}
}

// Back to YouTube: the lesson is an ordinary one again, and stays the only one.
func TestBackToYouTubeInASyncedSeries(t *testing.T) {
	f := newSyncedFilms(t)
	lesson := f.lesson(1)
	with := f.films.inPlace(lesson.ID, false)
	before := f.lessons()
	back, err := f.films.update(with, ItemInput{VideoSource: Some("youtube"), YouTubeURL: with.previousLink(), OwnVideoAssetID: Some(with.OwnVideo.AssetID)})
	f.must(err)
	if value(back.YouTubeVideoID) != *lesson.YouTubeVideoID || back.FollowsYouTube {
		t.Errorf("back on YouTube the lesson reads %+v", back)
	}
	f.synced()
	f.synced()
	if after := f.lessons(); len(after) != len(before) || !slices.Contains(after, "1 "+*lesson.YouTubeVideoID+" published") {
		t.Errorf("lessons = %v", after)
	}
	// And now its video has a say again.
	f.privacy("private", *lesson.YouTubeVideoID)
	f.days(3)
	f.synced()
	f.synced()
	f.wantStatus("back on YouTube, and its video is gone", lesson.ID, hidden)
}

func (i Item) previousLink() Optional[string] { return Some(value(i.PreviousYouTubeURL)) }
