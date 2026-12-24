package content

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

// checkMayHide is how many lessons and lectures one run of the daily check hides
// by itself. From the next one on it hides none, and an admin is asked (FR-018).
//
// It is the length of the longest series that has no brake: a whole series of
// three could always go without a question. One question too many costs an admin
// one press; one lesson too many has to be published again by hand.
const checkMayHide = brakeFrom - 1

// checkRun is how long a run takes: every video is looked at once in it, in
// parts of 50 and at different hours. A limit for one part would let a wrong
// answer of YouTube hide the whole site part by part.
const checkRun = videoCheckEvery

// UnfoundVideos is the question to an admin while more lessons and lectures are
// without their videos than one run may hide. Without a question there are no
// lessons in it.
type UnfoundVideos struct {
	Limit   int             `json:"limit"`
	Lessons []UnfoundLesson `json:"lessons"`
}

// UnfoundLesson is a lesson that visitors see and whose video the daily check
// did not find. A lecture has no series and no number.
type UnfoundLesson struct {
	ID          string  `json:"id"`
	SeriesTitle *string `json:"series_title"`
	Number      *int    `json:"number"`
	Title       string  `json:"title"`

	videoID string
	// missingSince is the first look that did not find it.
	missingSince time.Time
}

// unfound are all lessons and lectures of the site that would be hidden because
// of the daily check alone. What left a playlist is hidden by its sync, and a
// series whose brake holds has a question of its own.
func (s *Service) unfound(ctx context.Context) ([]UnfoundLesson, error) {
	return collect(ctx, s.db, func(row pgx.CollectableRow) (UnfoundLesson, error) {
		var l UnfoundLesson
		err := row.Scan(&l.ID, &l.SeriesTitle, &l.Number, &l.Title, &l.videoID, &l.missingSince)
		return l, err
	}, `
		SELECT i.id::text, s.title, i.number, i.title, i.youtube_video_id, v.missing_since
		  FROM items i
		  JOIN youtube_videos v ON v.youtube_video_id = i.youtube_video_id
		  LEFT JOIN series s ON s.id = i.series_id
		  LEFT JOIN series_videos p ON p.series_id = i.series_id AND p.youtube_video_id = i.youtube_video_id
		 WHERE i.deleted_at IS NULL AND i.state = 'published' AND NOT i.video_gone AND v.missing_since IS NOT NULL
		   AND NOT COALESCE(p.gone, false) AND s.missing_held_at IS NULL
		 ORDER BY s.title NULLS LAST, s.id, i.number, i.title, i.id`)
}

// tooManyUnfound tells whether these are more than what is left of the run. The
// first look counts too: when many videos are missing, their second looks come
// one after another, and the first of them must not find room.
//
// The run is the one in which the first of them went missing. So a question
// stays until an admin answers or the videos are back, and not until tomorrow.
//
// The lessons are read before this counts what was hidden, so one that another
// worker hides in between is counted twice and never left out.
func (s *Service) tooManyUnfound(ctx context.Context, lessons []UnfoundLesson) (bool, error) {
	if len(lessons) == 0 {
		return false, nil
	}
	first := slices.MinFunc(lessons, func(a, b UnfoundLesson) int { return a.missingSince.Compare(b.missingSince) }).missingSince
	hidden, err := one(ctx, s.db, pgx.RowTo[int], `SELECT count(*) FROM items WHERE hidden_by_check_at > $1`, first.Add(-checkRun))
	return hidden+len(lessons) > checkMayHide, err
}

// hideUnfound hides the lessons and lectures whose videos two looks did not
// find, or none of them when they are too many for one run. Only those whose
// videos were looked at just now: when most of many are back, the others may be
// back too, and their next look says so.
func (s *Service) hideUnfound(ctx context.Context, looked []string, now time.Time) error {
	lessons, err := s.unfound(ctx)
	if err != nil {
		return err
	}
	tooMany, err := s.tooManyUnfound(ctx, lessons)
	if err != nil {
		return err
	}
	if tooMany {
		if _, err := s.db.Exec(ctx, `UPDATE youtube_videos SET check_next_at = $2 WHERE youtube_video_id = ANY($1) AND check_next_at > $2`,
			videosOf(lessons), now.Add(heldLook)); err != nil {
			return fmt.Errorf("looking again soon: %w", err)
		}
		return nil
	}
	fresh := slices.DeleteFunc(lessons, func(l UnfoundLesson) bool { return !slices.Contains(looked, l.videoID) })
	if len(fresh) == 0 {
		return nil
	}
	_, err = s.hideLessons(ctx, youTubeSync, fresh, hideGone, now)
	return err
}

// hideLessons hides those of the lessons that are still to be hidden when it has
// locked them: first their series, then the lessons, as everywhere.
func (s *Service) hideLessons(ctx context.Context, actor Actor, lessons []UnfoundLesson, allowed permission, now time.Time) (int, error) {
	ids := make([]string, len(lessons))
	for index, lesson := range lessons {
		ids[index] = lesson.ID
	}
	hidden := 0
	err := s.write(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM series WHERE id IN (SELECT series_id FROM items WHERE id = ANY($1::uuid[])) ORDER BY id FOR UPDATE`, ids); err != nil {
			return fmt.Errorf("locking the series: %w", err)
		}
		locked, err := collect(ctx, tx, scanVideoLesson, videoLessonSQL+`AND i.id = ANY($1::uuid[]) AND NOT EXISTS (
			SELECT 1 FROM series s WHERE s.id = i.series_id AND s.missing_held_at IS NOT NULL) ORDER BY i.id FOR UPDATE OF i`, ids)
		if err != nil {
			return err
		}
		result, err := s.changeLessons(ctx, tx, actor, locked, allowed, now)
		hidden = result.hidden
		return err
	})
	return hidden, err
}

func videosOf(lessons []UnfoundLesson) []string {
	videos := make([]string, len(lessons))
	for index, lesson := range lessons {
		videos[index] = lesson.videoID
	}
	slices.Sort(videos)
	return slices.Compact(videos)
}

// UnfoundVideos asks an admin about the lessons and lectures that the daily
// check did not hide, because they are too many.
func (s *Service) UnfoundVideos(ctx context.Context) (UnfoundVideos, error) {
	question := UnfoundVideos{Limit: checkMayHide, Lessons: []UnfoundLesson{}}
	lessons, err := s.unfound(ctx)
	if err != nil {
		return question, err
	}
	tooMany, err := s.tooManyUnfound(ctx, lessons)
	if tooMany {
		question.Lessons = lessons
	}
	return question, err
}

// ConfirmUnfound hides them, because an admin looked and said so. As with a
// series, YouTube is asked once more first; without an answer nothing is hidden,
// and neither when there are more than `expected`.
func (s *Service) ConfirmUnfound(ctx context.Context, actor Actor, expected int) (int, error) {
	lessons, err := s.unfound(ctx)
	if err != nil || len(lessons) == 0 {
		return 0, err
	}
	videos := videosOf(lessons)
	found, err := s.youtube.For(youtube.UseAdmin).Videos(ctx, videos)
	if err != nil {
		return 0, err
	}
	now := s.now()
	if err := s.storeCheck(ctx, videos, found, now); err != nil {
		return 0, err
	}
	if lessons, err = s.unfound(ctx); err != nil {
		return 0, err
	}
	if len(lessons) > expected {
		return 0, &MissingChangedError{len(lessons)}
	}
	return s.hideLessons(ctx, actor, lessons, hideMissing, now)
}
