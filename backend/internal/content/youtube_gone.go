package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

// What an admin has to look at (research R14).
const (
	ReviewVideoGone     = "video_gone"
	ReviewVideoBack     = "video_back"
	ReviewNotEmbeddable = "not_embeddable"
)

// HiddenRemoved is the reason of a lesson that the site hid, because its video
// is gone (BR-Y3).
const HiddenRemoved = "removed_from_youtube"

const (
	// brakeFrom is the smallest series that has a brake. In a smaller one, more
	// than half is one or two videos.
	brakeFrom = 4
	// heldLook is how often missing videos are looked at while the brake holds.
	heldLook = 6 * time.Hour
)

// MissingVideos is the question to an admin while the brake holds: these are the
// published lessons that would be hidden (FR-016).
type MissingVideos struct {
	HeldSince time.Time       `json:"held_since"`
	Lessons   []MissingLesson `json:"lessons"`
}

type MissingLesson struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
	Title  string `json:"title"`
}

// MissingChangedError refuses to hide more lessons than the admin saw.
type MissingChangedError struct{ Count int }

func (e *MissingChangedError) Error() string {
	return fmt.Sprintf("the videos of %d lessons are missing now", e.Count)
}

// videoLesson is a lesson, or a lecture, whose video is missing or was.
type videoLesson struct {
	Item
	// missing: at least the last look did not find the video, in the playlist or
	// on YouTube. gone: two looks did not (FR-016).
	missing, gone bool
	// left: two readings of the playlist did not have it, whatever the daily
	// check says.
	left bool
	// looked is false for a lesson out of the trash whose video waits for a look.
	looked bool
}

// wouldHide is a lesson that visitors see and whose video they cannot watch.
func (l videoLesson) wouldHide() bool {
	return l.State == StatePublished && !l.videoGone && l.missing
}

type videoChange int

const (
	nothingToDo videoChange = iota
	hideLesson
	sayGone
	sayBack
	// forgetGone: the admin has decided already, and is told about the next change.
	forgetGone
)

// permission is what a series allows to be hidden.
type permission int

const (
	// hideLeft hides what left the playlist. What only the daily check misses
	// waits for hideUnfound, which counts the whole site.
	hideLeft permission = iota
	// hideNothing: the brake holds, and an admin is asked.
	hideNothing
	// hideGone hides what two looks did not find, as part of a day's run.
	hideGone
	// hideMissing: an admin answered, and YouTube was asked again.
	hideMissing
)

// change is the table of research R7. What was dealt with once is left alone
// until the video changes, so an admin's decision stays (FR-017).
func (l videoLesson) change(allowed permission) videoChange {
	switch {
	case l.wouldHide() && (allowed == hideMissing || allowed == hideGone && l.gone || allowed == hideLeft && l.left):
		return hideLesson
	case l.gone && !l.videoGone && l.State == StateDraft:
		return sayGone
	case l.missing || !l.looked || !l.videoGone:
		return nothingToDo
	case l.State == StateDraft || value(l.HiddenReason) == HiddenRemoved:
		return sayBack
	}
	return forgetGone
}

// brake is the one rule for the sync and the daily check (FR-016). It counts the
// whole series and never the videos of one run, which are mostly the missing ones.
func brake(published int, lessons []videoLesson) bool {
	missing := 0
	for _, lesson := range lessons {
		if lesson.wouldHide() {
			missing++
		}
	}
	return published >= brakeFrom && missing*2 > published
}

const videoLessonSQL = `SELECT i.id::text, i.series_id::text, i.number, i.title, i.state, i.hidden_reason, i.version, i.review_reason, i.video_gone,
	       p.missing_since IS NOT NULL OR v.missing_since IS NOT NULL, COALESCE(p.gone, false) OR COALESCE(v.gone, false),
	       COALESCE(p.gone, false), v.checked_at IS NOT NULL
	  FROM items i
	  LEFT JOIN series_videos p ON p.series_id = i.series_id AND p.youtube_video_id = i.youtube_video_id
	  LEFT JOIN youtube_videos v ON v.youtube_video_id = i.youtube_video_id
	 WHERE i.deleted_at IS NULL AND (i.video_gone OR p.missing_since IS NOT NULL OR v.missing_since IS NOT NULL) `

func scanVideoLesson(row pgx.CollectableRow) (videoLesson, error) {
	var l videoLesson
	err := row.Scan(&l.ID, &l.SeriesID, &l.Number, &l.Title, &l.State, &l.HiddenReason, &l.Version, &l.ReviewReason, &l.videoGone,
		&l.missing, &l.gone, &l.left, &l.looked)
	return l, err
}

// followed is what the lessons of a series were changed to.
type followed struct{ hidden, marked int }

// followVideos brings the lessons of a series in line with what is known about
// their videos, except for hiding what only the daily check misses. The caller has
// locked the series and stored its reading. There is no brake when an admin has
// just confirmed.
func (s *Service) followVideos(ctx context.Context, tx pgx.Tx, actor Actor, seriesID string, confirmed bool, now time.Time) (followed, error) {
	lessons, err := collect(ctx, tx, scanVideoLesson, videoLessonSQL+`AND i.series_id = $1::uuid ORDER BY i.id FOR UPDATE OF i`, seriesID)
	if err != nil {
		return followed{}, err
	}
	allowed := hideMissing
	if !confirmed {
		published, err := one(ctx, tx, pgx.RowTo[int],
			`SELECT count(*) FROM items WHERE series_id = $1::uuid AND deleted_at IS NULL AND state = 'published'`, seriesID)
		if err != nil {
			return followed{}, err
		}
		allowed = hideLeft
		if brake(published, lessons) {
			allowed = hideNothing
		}
	}
	held := allowed == hideNothing
	if _, err := tx.Exec(ctx, `UPDATE series SET missing_held_at = CASE WHEN $2 THEN $3::timestamptz END
		WHERE id = $1::uuid AND (missing_held_at IS NOT NULL) <> $2`, seriesID, held, now); err != nil {
		return followed{}, fmt.Errorf("holding or freeing the brake: %w", err)
	}
	if held {
		if _, err := tx.Exec(ctx, `
			UPDATE youtube_videos SET check_next_at = $2 WHERE missing_since IS NOT NULL AND check_next_at > $2 AND youtube_video_id IN (
				SELECT youtube_video_id FROM items WHERE series_id = $1::uuid AND deleted_at IS NULL)`, seriesID, now.Add(heldLook)); err != nil {
			return followed{}, fmt.Errorf("looking again soon: %w", err)
		}
	}
	return s.changeLessons(ctx, tx, actor, lessons, allowed, now)
}

// followLectures is the same for lectures. No playlist has a say about them, so
// hideUnfound does all their hiding.
func (s *Service) followLectures(ctx context.Context, tx pgx.Tx, videoIDs []string, now time.Time) error {
	lectures, err := collect(ctx, tx, scanVideoLesson,
		videoLessonSQL+`AND i.series_id IS NULL AND i.youtube_video_id = ANY($1) ORDER BY i.id FOR UPDATE OF i`, videoIDs)
	if err != nil {
		return err
	}
	_, err = s.changeLessons(ctx, tx, youTubeSync, lectures, hideNothing, now)
	return err
}

func (s *Service) changeLessons(ctx context.Context, tx pgx.Tx, actor Actor, lessons []videoLesson, allowed permission, now time.Time) (followed, error) {
	var result followed
	for _, lesson := range lessons {
		change := lesson.change(allowed)
		if change == nothingToDo {
			continue
		}
		// A mark alone keeps the version: an admin who has the form open changes
		// something else.
		if change == hideLesson {
			if _, err := tx.Exec(ctx, `UPDATE items SET state = 'hidden', hidden_reason = $2, review_reason = $3, video_gone = true,
				hidden_by_check_at = CASE WHEN $4 THEN $5::timestamptz ELSE hidden_by_check_at END,
				updated_at = now(), version = version + 1 WHERE id = $1::uuid`,
				lesson.ID, HiddenRemoved, ReviewVideoGone, allowed == hideGone, now); err != nil {
				return result, fmt.Errorf("hiding a lesson without its video: %w", err)
			}
			result.hidden++
			if err := s.audit(ctx, tx, actor, lesson.target()+"_HIDDEN", lesson.target(), lesson.ID, lesson.Version+1,
				map[string]any{"title": lesson.Title, "from": lesson.State, "to": StateHidden, "reason": HiddenRemoved}); err != nil {
				return result, err
			}
			continue
		}
		mark := lesson.ReviewReason
		switch change {
		case sayGone:
			mark = ptrTo(ReviewVideoGone)
		case sayBack:
			mark = ptrTo(ReviewVideoBack)
		}
		if _, err := tx.Exec(ctx, `UPDATE items SET review_reason = $2, video_gone = $3 WHERE id = $1::uuid`,
			lesson.ID, mark, change == sayGone); err != nil {
			return result, fmt.Errorf("marking a lesson: %w", err)
		}
		if change == forgetGone {
			continue
		}
		result.marked++
		diff := changes{}
		diff.add("review_reason", value(lesson.ReviewReason), value(mark))
		if err := s.audit(ctx, tx, actor, lesson.target()+"_UPDATED", lesson.target(), lesson.ID, lesson.Version, map[string]any{"changes": diff}); err != nil {
			return result, err
		}
	}
	return result, nil
}

func ptrTo[T any](value T) *T { return &value }

// followEmbedding marks the lessons whose video may no longer be played on other
// sites, and takes the mark away when it may again. It runs before the answer is
// stored, because only a change is news.
func followEmbedding(ctx context.Context, tx pgx.Tx, found map[string]youtube.Video) error {
	var open, closed []string
	for id, video := range found {
		if video.Embeddable {
			open = append(open, id)
		} else {
			closed = append(closed, id)
		}
	}
	for _, step := range []struct {
		query string
		ids   []string
	}{
		{`UPDATE items i SET review_reason = 'not_embeddable' FROM youtube_videos v
		   WHERE v.youtube_video_id = i.youtube_video_id AND v.youtube_video_id = ANY($1) AND v.embeddable IS DISTINCT FROM false
		     AND i.deleted_at IS NULL AND i.state <> 'hidden' AND i.review_reason IS NULL`, closed},
		{`UPDATE items SET review_reason = NULL WHERE youtube_video_id = ANY($1) AND review_reason = 'not_embeddable'`, open},
	} {
		if len(step.ids) == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, step.query, step.ids); err != nil {
			return fmt.Errorf("following whether a video may be embedded: %w", err)
		}
	}
	return nil
}

// recountHeld counts the series again whose brake holds: an admin may have
// solved it by hand. It asks YouTube nothing.
func (s *Service) recountHeld(ctx context.Context, now time.Time) error {
	held, err := collect(ctx, s.db, pgx.RowTo[string],
		`SELECT id::text FROM series WHERE missing_held_at IS NOT NULL AND deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return err
	}
	for _, id := range held {
		if err := s.write(ctx, func(tx pgx.Tx) error {
			_, err := one(ctx, tx, pgx.RowTo[string],
				`SELECT id::text FROM series WHERE id = $1::uuid AND deleted_at IS NULL AND missing_held_at IS NOT NULL FOR UPDATE`, id)
			if errors.Is(err, ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			_, err = s.followVideos(ctx, tx, youTubeSync, id, false, now)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// missingVideos is nil unless the brake holds.
func (s *Service) missingVideos(ctx context.Context, series Series) (*MissingVideos, error) {
	if series.missingHeldAt == nil {
		return nil, nil
	}
	lessons, err := wouldHide(ctx, s.db, series.ID)
	if err != nil || len(lessons) == 0 {
		return nil, err
	}
	missing := MissingVideos{HeldSince: *series.missingHeldAt, Lessons: make([]MissingLesson, len(lessons))}
	for index, lesson := range lessons {
		missing.Lessons[index] = MissingLesson{lesson.ID, *lesson.Number, lesson.Title}
	}
	return &missing, nil
}

func wouldHide(ctx context.Context, db querier, seriesID string) ([]videoLesson, error) {
	lessons, err := collect(ctx, db, scanVideoLesson, videoLessonSQL+`AND i.series_id = $1::uuid ORDER BY i.number`, seriesID)
	if err != nil {
		return nil, err
	}
	hide := lessons[:0]
	for _, lesson := range lessons {
		if lesson.wouldHide() {
			hide = append(hide, lesson)
		}
	}
	return hide, nil
}

// ConfirmMissing hides the lessons of the videos that are still missing, because
// an admin looked and said so. YouTube is asked once more first; without an
// answer nothing is hidden, and neither when there are more than `expected`.
func (s *Service) ConfirmMissing(ctx context.Context, actor Actor, id string, expected int) (int, error) {
	if err := knownID(id); err != nil {
		return 0, err
	}
	now := s.now()
	claim, err := one(ctx, s.db, scanSyncClaim, fmt.Sprintf(claimSeriesSQL, `
		SELECT id FROM series WHERE id = $3::uuid AND deleted_at IS NULL AND (sync_claim_until IS NULL OR sync_claim_until <= $1)
		   FOR UPDATE`), now, now.Add(syncClaimTime), id)
	if errors.Is(err, ErrNotFound) {
		if _, err := one(ctx, s.db, pgx.RowTo[string], `SELECT id::text FROM series WHERE id = $1::uuid AND deleted_at IS NULL`, id); err != nil {
			return 0, err
		}
		return 0, ErrSyncRunning
	}
	if err != nil {
		return 0, err
	}
	hidden, err := s.confirmMissing(ctx, actor, claim, expected)
	if err != nil {
		// The time of the caller may be over, and the series still has to be free.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, freeErr := s.db.Exec(ctx, freeSeriesSQL, claim.seriesID, claim.claim); freeErr != nil {
			return 0, errors.Join(err, fmt.Errorf("freeing the series: %w", freeErr))
		}
	}
	return hidden, err
}

func (s *Service) confirmMissing(ctx context.Context, actor Actor, claim syncClaim, expected int) (int, error) {
	synced, err := one(ctx, s.db, pgx.RowTo[bool], `SELECT sync_enabled FROM series WHERE id = $1::uuid`, claim.seriesID)
	if err != nil {
		return 0, err
	}
	asked, err := collect(ctx, s.db, pgx.RowTo[string], `
		SELECT DISTINCT i.youtube_video_id FROM items i
		  LEFT JOIN series_videos p ON p.series_id = i.series_id AND p.youtube_video_id = i.youtube_video_id
		  LEFT JOIN youtube_videos v ON v.youtube_video_id = i.youtube_video_id
		 WHERE i.series_id = $1::uuid AND i.deleted_at IS NULL AND (p.missing_since IS NOT NULL OR v.missing_since IS NOT NULL)`, claim.seriesID)
	if err != nil {
		return 0, err
	}
	var places []playlistVideo
	if synced {
		if places, err = s.readChanges(ctx, youtube.UseAdmin, claim); err != nil {
			return 0, err
		}
	}
	found, err := s.youtube.For(youtube.UseAdmin).Videos(ctx, asked)
	if err != nil {
		return 0, err
	}

	hidden, changed := 0, 0
	err = s.write(ctx, func(tx pgx.Tx) error {
		hidden, changed = 0, 0
		now := s.now()
		series, err := lockClaimed(ctx, tx, claim)
		if err != nil {
			return err
		}
		if series.synced && synced {
			if _, _, err := s.storePlaylist(ctx, tx, claim.seriesID, series, places, now); err != nil {
				return err
			}
		}
		if err := s.storeFacts(ctx, tx, asked, found, now); err != nil {
			return err
		}
		missing, err := wouldHide(ctx, tx, claim.seriesID)
		if err != nil {
			return err
		}
		confirmed := len(missing) <= expected
		if !confirmed {
			// What was read stays, so the admin sees the new list.
			changed = len(missing)
		}
		// Other series and lectures with these videos hear of it from the check.
		if _, err := tx.Exec(ctx, `UPDATE youtube_videos v SET check_next_at = $3 WHERE youtube_video_id = ANY($2) AND EXISTS (
			SELECT 1 FROM items i WHERE i.youtube_video_id = v.youtube_video_id AND i.deleted_at IS NULL AND i.series_id IS DISTINCT FROM $1::uuid)`,
			claim.seriesID, asked, now); err != nil {
			return fmt.Errorf("telling the other series: %w", err)
		}
		result, err := s.followVideos(ctx, tx, actor, claim.seriesID, confirmed, now)
		if err != nil {
			return err
		}
		hidden = result.hidden
		if hidden > 0 {
			if err := s.audit(ctx, tx, actor, "SERIES_MISSING_CONFIRMED", "SERIES", claim.seriesID, 0, map[string]any{"hidden": hidden}); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, freeSeriesSQL, claim.seriesID, claim.claim)
		return err
	})
	if err != nil {
		return 0, err
	}
	if changed > 0 {
		return 0, &MissingChangedError{changed}
	}
	return hidden, nil
}

// VideoDecision is what an admin does about a lesson that has a mark (D4).
type VideoDecision string

const (
	DecidePublish    VideoDecision = "publish"
	DecideAudioOnly  VideoDecision = "audio_only"
	DecideKeepHidden VideoDecision = "keep_hidden"
)

// ReviewVideo carries out the decision and takes the mark away. The site then
// leaves the lesson alone until its video changes again (FR-017).
func (s *Service) ReviewVideo(ctx context.Context, actor Actor, id string, version int, decision VideoDecision) (Item, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		if decision == DecideAudioOnly {
			// It takes the video off the lesson, as UpdateItem can.
			if err := lockSeriesOfItem(ctx, tx, id); err != nil {
				return err
			}
		}
		before, err := lockItem(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if before.VideoSource == ownVideo {
			// The question was about a video of YouTube (spec 005).
			return &FieldError{"decision", CodeInvalid}
		}
		to, removeVideo := StatePublished, false
		switch decision {
		case DecidePublish:
			if before.VideoSource == "none" && before.audioID == nil {
				return ErrNoPlayableMedia
			}
		case DecideAudioOnly:
			if before.audioID == nil {
				return ErrNoPlayableMedia
			}
			removeVideo = true
		case DecideKeepHidden:
			if to = before.State; to == StatePublished {
				return &FieldError{"decision", CodeInvalid}
			}
		default:
			return &FieldError{"decision", CodeInvalid}
		}
		var reason *string
		if to == StateHidden {
			// From now on it is hidden by an admin, and not by the site.
			reason = ptrTo(HiddenManual)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE items SET state = $2, hidden_reason = $3, review_reason = NULL,
			       published_at = CASE WHEN $2 = 'published' THEN COALESCE(published_at, now()) ELSE published_at END,
			       video_source = CASE WHEN $4 THEN 'none' ELSE video_source END,
			       youtube_video_id = CASE WHEN $4 THEN NULL ELSE youtube_video_id END,
			       video_gone = video_gone AND NOT $4, locally_edited = locally_edited OR $4,
			       updated_by = $5::uuid, updated_at = now(), version = version + 1
			 WHERE id = $1::uuid
		`, id, string(to), reason, removeVideo, actor.AccountID); err != nil {
			return fmt.Errorf("deciding about a video: %w", err)
		}
		return s.audit(ctx, tx, actor, "LESSON_VIDEO_REVIEWED", before.target(), id, version+1, map[string]any{
			"title": before.Title, "about": value(before.ReviewReason), "decision": decision, "from": before.State, "to": to,
		})
	})
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(ctx, id)
}

// choseVideo notes that an admin gave a lesson a video which the playlist does
// not have any more. They know, so from now on its absence means nothing, until
// the playlist has it again (research R7).
func choseVideo(ctx context.Context, tx pgx.Tx, lesson Item) error {
	if lesson.SeriesID == nil || lesson.YouTubeVideoID == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE series_videos SET missing_since = NULL, gone = false, chosen_by_admin = true
		WHERE series_id = $1::uuid AND youtube_video_id = $2 AND missing_since IS NOT NULL`, *lesson.SeriesID, *lesson.YouTubeVideoID); err != nil {
		return fmt.Errorf("remembering whose choice a video is: %w", err)
	}
	return nil
}
