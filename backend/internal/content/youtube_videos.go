package content

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

const (
	// videosPerCheck is what YouTube answers for one unit.
	videosPerCheck = 50
	// checkRetry is when a video is due again whose check failed or was stopped.
	checkRetry = 10 * time.Minute
	// secondLook is when a video that was not found is asked for again, as often
	// as goneAfter fits into it.
	secondLook = 6 * goneAfter
	// factsKept is how long YouTube allows keeping what was read, without
	// reading it again (FR-036).
	factsKept = 30 * 24 * time.Hour
)

// CheckVideos looks at the videos of lessons and lectures that have waited
// longest: their lengths, whether they still play, and the texts that follow
// them (research R6, R7). It returns how many it asked for. Without a key it
// only forgets what has become too old, and counts again.
func (s *Service) CheckVideos(ctx context.Context) (int, error) {
	now := s.now()
	if err := s.tidyVideos(ctx, now); err != nil {
		return 0, err
	}
	if err := s.recountHeld(ctx, now); err != nil {
		return 0, err
	}
	asked, err := s.checkDue(ctx, now)
	if err != nil || len(asked) == 0 {
		return len(asked), err
	}
	return len(asked), s.hideUnfound(ctx, asked, now)
}

func (s *Service) checkDue(ctx context.Context, now time.Time) (asked []string, err error) {
	if !s.youtube.Connected() {
		return nil, nil
	}
	// Moving the time on is the claim: a second worker finds other videos, and
	// one that is stopped leaves videos that are due again soon.
	ids, err := collect(ctx, s.db, pgx.RowTo[string], `
		UPDATE youtube_videos SET check_next_at = $2 WHERE youtube_video_id IN (
			SELECT youtube_video_id FROM youtube_videos WHERE check_next_at <= $1
			 ORDER BY check_next_at, youtube_video_id LIMIT $3 FOR UPDATE SKIP LOCKED)
		RETURNING youtube_video_id`, now, now.Add(checkRetry), videosPerCheck)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	found, err := s.youtube.For(youtube.UseSync).Videos(ctx, ids)
	if err != nil {
		return ids, s.postponeCheck(ctx, ids, now, err)
	}
	return ids, s.storeCheck(ctx, ids, found, now)
}

// LinkCheck tells an admin whether the video of a link can be played on the site
// (FR-019).
type LinkCheck struct {
	YouTubeID   string  `json:"youtube_id"`
	Title       *string `json:"title"`
	DurationSec *int    `json:"duration_sec"`
	Playable    bool    `json:"playable"`
	// Reason is one of the reasons a playlist's video is left out for, or null.
	Reason *string `json:"reason"`
}

// CheckLink asks about one video and stores nothing. An unlisted video plays, so
// it is good enough for an admin who chose it.
func (s *Service) CheckLink(ctx context.Context, link string) (LinkCheck, error) {
	id, err := ParseYouTubeID(link)
	if err != nil {
		return LinkCheck{}, &FieldError{"url", CodeNotYouTube}
	}
	found, err := s.youtube.For(youtube.UseAdmin).Videos(ctx, []string{id})
	if err != nil {
		return LinkCheck{}, err
	}
	video, shown := found[id]
	check := LinkCheck{YouTubeID: id, Title: titleOf(video)}
	if video.DurationSec > 0 {
		check.DurationSec = &video.DurationSec
	}
	switch reason := whyNot(youtube.Entry{VideoID: id, Available: true}, video, shown); reason {
	case "", LeftOutUnlisted:
		check.Playable = true
	default:
		check.Reason = &reason
	}
	return check, nil
}

// tidyVideos gives each video in use a row, removes the rows of the others, and
// deletes what nobody has read again for 30 days.
func (s *Service) tidyVideos(ctx context.Context, now time.Time) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		for _, step := range []struct {
			what, query string
			args        []any
		}{
			{"adding the videos in use", `
				INSERT INTO youtube_videos (youtube_video_id, check_next_at)
				SELECT DISTINCT i.youtube_video_id, $1::timestamptz FROM items i
				 WHERE i.youtube_video_id IS NOT NULL AND i.deleted_at IS NULL
				   AND NOT EXISTS (SELECT 1 FROM youtube_videos v WHERE v.youtube_video_id = i.youtube_video_id)
				 ORDER BY 1 ON CONFLICT DO NOTHING`, []any{now}},
			{"removing the videos not in use", `
				DELETE FROM youtube_videos v WHERE NOT EXISTS (
					SELECT 1 FROM items i WHERE i.youtube_video_id = v.youtube_video_id AND i.deleted_at IS NULL)`, nil},
			{"forgetting old lengths", `
				UPDATE youtube_videos SET duration_sec = NULL, embeddable = NULL
				 WHERE checked_at < $1 AND (duration_sec IS NOT NULL OR embeddable IS NOT NULL)`, []any{now.Add(-factsKept)}},
			{"forgetting old titles", `
				UPDATE series_videos SET title = NULL WHERE title IS NOT NULL AND read_at < $1`, []any{now.Add(-factsKept)}},
		} {
			if _, err := tx.Exec(ctx, step.query, step.args...); err != nil {
				return fmt.Errorf("%s: %w", step.what, err)
			}
		}
		return nil
	})
}

// postponeCheck gives the failure back. When the day's units are used up, these
// videos wait for the next day; otherwise the claim says when to try again.
func (s *Service) postponeCheck(ctx context.Context, ids []string, now time.Time, failure error) error {
	if youtube.OutcomeOf(failure) != youtube.Quota {
		return failure
	}
	next, err := youtube.NextDay(now)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `UPDATE youtube_videos SET check_next_at = $2 WHERE youtube_video_id = ANY($1)`, ids, next); err != nil {
		return errors.Join(failure, fmt.Errorf("waiting for the next day: %w", err))
	}
	return failure
}

func (s *Service) storeCheck(ctx context.Context, ids []string, found map[string]youtube.Video, now time.Time) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		// First the series, then their lessons, then the videos, as the sync does.
		series, err := collect(ctx, tx, pgx.RowTo[string], `
			SELECT id::text FROM series WHERE deleted_at IS NULL AND id IN (
				SELECT series_id FROM items WHERE youtube_video_id = ANY($1) AND deleted_at IS NULL) ORDER BY id FOR UPDATE`, ids)
		if err != nil {
			return err
		}
		if err := s.followTexts(ctx, tx, found); err != nil {
			return err
		}
		if err := followEmbedding(ctx, tx, found); err != nil {
			return err
		}
		if err := s.storeFacts(ctx, tx, ids, found, now); err != nil {
			return err
		}
		for _, id := range series {
			if _, err := s.followVideos(ctx, tx, youTubeSync, id, false, now); err != nil {
				return err
			}
		}
		return s.followLectures(ctx, tx, ids, now)
	})
}

// followTexts brings a changed title, description or date to the lessons whose
// texts no admin has touched (FR-014). It raises the version, so an admin with
// the form open is told instead of overwriting it.
func (s *Service) followTexts(ctx context.Context, tx pgx.Tx, found map[string]youtube.Video) error {
	ids := make([]string, 0, len(found))
	for id := range found {
		ids = append(ids, id)
	}
	lessons, err := collect(ctx, tx, scanItem, itemSQL+`
		WHERE i.youtube_video_id = ANY($1) AND i.deleted_at IS NULL AND NOT i.locally_edited ORDER BY i.id FOR UPDATE OF i`, ids)
	if err != nil {
		return err
	}
	for _, lesson := range lessons {
		text := s.textOf(found[*lesson.YouTubeVideoID])
		if text.title == "" {
			continue
		}
		diff := changes{}
		diff.add("title", lesson.Title, text.title)
		diff.text("description", lesson.Description, text.description)
		diff.add("recorded_at", lesson.RecordedAt, text.recordedAt)
		if len(diff) == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE items SET title = $2, description = $3, recorded_at = $4::date, updated_at = now(), version = version + 1
			WHERE id = $1::uuid`, lesson.ID, text.title, text.description, text.recordedAt); err != nil {
			return fmt.Errorf("following the title of a video: %w", err)
		}
		kind := "ITEM"
		if lesson.SeriesID != nil {
			kind = "LESSON"
		}
		if err := s.audit(ctx, tx, youTubeSync, kind+"_UPDATED", kind, lesson.ID, lesson.Version+1, map[string]any{"changes": diff}); err != nil {
			return err
		}
	}
	return nil
}

// storeFacts writes what a complete answer says about each video that was asked
// for. One that is not in it may not be watched any more; it is gone when a
// second look does not find it either. The first miss brings the other videos of
// the same series forward, so that the second look knows how many are missing.
func (s *Service) storeFacts(ctx context.Context, tx pgx.Tx, ids []string, found map[string]youtube.Video, now time.Time) error {
	ids = slices.Sorted(slices.Values(ids))
	here, lengths, embeddable := make([]bool, len(ids)), make([]int, len(ids)), make([]bool, len(ids))
	for index, id := range ids {
		video, ok := found[id]
		here[index], lengths[index], embeddable[index] = ok, video.DurationSec, video.Embeddable
	}
	// The rows are locked in one order, so two workers do not wait for each other.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM youtube_videos WHERE youtube_video_id = ANY($1) ORDER BY youtube_video_id FOR UPDATE`, ids); err != nil {
		return fmt.Errorf("locking the videos: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE youtube_videos v
		   SET duration_sec = NULLIF(a.length, 0), embeddable = a.embeddable, missing_since = NULL, gone = false,
		       checked_at = $5, check_next_at = $6
		  FROM unnest($1::text[], $2::bool[], $3::int[], $4::bool[]) AS a (id, here, length, embeddable)
		 WHERE v.youtube_video_id = a.id AND a.here
	`, ids, here, lengths, embeddable, now, now.Add(videoCheckEvery)); err != nil {
		return fmt.Errorf("storing what YouTube says about the videos: %w", err)
	}
	betweenLooks := s.betweenLooks()
	missed, err := collect(ctx, tx, pgx.RowTo[string], `
		UPDATE youtube_videos v
		   SET missing_since = COALESCE(v.missing_since, $3), gone = second.look,
		       duration_sec = CASE WHEN second.look THEN NULL ELSE v.duration_sec END,
		       embeddable = CASE WHEN second.look THEN NULL ELSE v.embeddable END,
		       checked_at = $3, check_next_at = CASE WHEN second.look THEN $6::timestamptz ELSE $5::timestamptz END
		  FROM (SELECT a.id, o.gone OR COALESCE(o.missing_since <= $4, false) AS look
		          FROM unnest($1::text[], $2::bool[]) AS a (id, here) JOIN youtube_videos o ON o.youtube_video_id = a.id
		         WHERE NOT a.here) AS second
		 WHERE v.youtube_video_id = second.id RETURNING CASE WHEN v.gone THEN '' ELSE v.youtube_video_id END
	`, ids, here, now, now.Add(-betweenLooks), now.Add(6*betweenLooks), now.Add(videoCheckEvery))
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE youtube_videos SET check_next_at = $2
		 WHERE check_next_at > $2 AND missing_since IS NULL AND (checked_at IS NULL OR checked_at <= $3) AND youtube_video_id IN (
			SELECT other.youtube_video_id FROM items missing JOIN items other ON other.series_id = missing.series_id AND other.deleted_at IS NULL
			 WHERE missing.youtube_video_id = ANY($1) AND missing.deleted_at IS NULL)
	`, missed, now, now.Add(-6*betweenLooks)); err != nil {
		return fmt.Errorf("looking at the rest of the series: %w", err)
	}
	return nil
}
