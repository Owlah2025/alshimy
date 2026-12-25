package content

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Owlah2025/alshimy/backend/internal/youtube"
)

// ErrSyncRunning refuses a second sync of a series while one is running.
var ErrSyncRunning = errors.New("the series is being synced")

const (
	// syncClaimTime is how long a sync is believed to run. One that was stopped
	// in the middle frees its series by itself after that.
	syncClaimTime = 2 * time.Minute
	// syncReadTime ends a reading before its claim does.
	syncReadTime = 90 * time.Second
	// goneAfter is the shortest time between the two readings that make a video
	// gone (FR-016).
	goneAfter = 10 * time.Minute
)

// betweenLooks is goneAfter. Only development may sync more often than that, and
// then it does not wait longer than for the next sync.
func (s *Service) betweenLooks() time.Duration { return min(goneAfter, s.syncInterval) }

// SyncResult is what one sync changed.
type SyncResult struct {
	Added   int `json:"added"`
	Hidden  int `json:"hidden"`
	Updated int `json:"updated"`
	// LeftOut is how many videos of the playlist are no lesson now.
	LeftOut int `json:"left_out"`
}

// syncClaim is a series that this program syncs now. Nobody else does until the
// claim ends, and nothing is written under a claim that somebody took over.
type syncClaim struct {
	seriesID, claim, playlistID string
}

const claimSeriesSQL = `UPDATE series SET sync_claim = gen_random_uuid(), sync_claim_until = $2
	 WHERE id = (%s) RETURNING id::text, sync_claim::text, COALESCE(youtube_playlist_id, '')`

const freeSeriesSQL = `UPDATE series SET sync_claim = NULL, sync_claim_until = NULL WHERE id = $1::uuid AND sync_claim = $2::uuid`

// SyncDue syncs the series that has waited longest, and tells whether there was
// one. The error is for the log: a failure is stored with its series.
func (s *Service) SyncDue(ctx context.Context) (bool, error) {
	now := s.now()
	claim, err := one(ctx, s.db, scanSyncClaim, fmt.Sprintf(claimSeriesSQL, `
		SELECT id FROM series
		 WHERE sync_next_at <= $1 AND sync_enabled AND deleted_at IS NULL AND (sync_claim_until IS NULL OR sync_claim_until <= $1)
		 ORDER BY sync_next_at, id LIMIT 1 FOR UPDATE SKIP LOCKED`), now, now.Add(syncClaimTime))
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = s.sync(ctx, youTubeSync, youtube.UseSync, claim)
	return true, err
}

// SyncSeries syncs one series because an admin asked.
func (s *Service) SyncSeries(ctx context.Context, actor Actor, id string) (SyncResult, error) {
	if err := knownID(id); err != nil {
		return SyncResult{}, err
	}
	now := s.now()
	claim, err := one(ctx, s.db, scanSyncClaim, fmt.Sprintf(claimSeriesSQL, `
		SELECT id FROM series
		 WHERE id = $3::uuid AND sync_enabled AND deleted_at IS NULL AND (sync_claim_until IS NULL OR sync_claim_until <= $1)
		 FOR UPDATE`), now, now.Add(syncClaimTime), id)
	if errors.Is(err, ErrNotFound) {
		enabled, err := one(ctx, s.db, pgx.RowTo[bool], `SELECT sync_enabled FROM series WHERE id = $1::uuid AND deleted_at IS NULL`, id)
		if err != nil {
			return SyncResult{}, err
		}
		if !enabled {
			return SyncResult{}, &FieldError{"sync_enabled", CodeInvalid}
		}
		return SyncResult{}, ErrSyncRunning
	}
	if err != nil {
		return SyncResult{}, err
	}
	return s.sync(ctx, actor, youtube.UseAdmin, claim)
}

func scanSyncClaim(row pgx.CollectableRow) (syncClaim, error) {
	var claim syncClaim
	err := row.Scan(&claim.seriesID, &claim.claim, &claim.playlistID)
	return claim, err
}

func (s *Service) sync(ctx context.Context, actor Actor, use youtube.Use, claim syncClaim) (SyncResult, error) {
	places, err := s.readChanges(ctx, use, claim)
	if err == nil {
		return s.storeReading(ctx, actor, claim, places)
	}
	// A program that is being stopped found out nothing about YouTube. Its claim
	// ends by itself.
	if errors.Is(ctx.Err(), context.Canceled) {
		return SyncResult{}, err
	}
	if storeErr := s.storeSyncProblem(ctx, claim, err); storeErr != nil {
		return SyncResult{}, storeErr
	}
	return SyncResult{}, err
}

// readChanges reads the whole playlist, and the details of the videos that are
// no lesson yet. For the others it matters only that they are in it.
func (s *Service) readChanges(ctx context.Context, use youtube.Use, claim syncClaim) ([]playlistVideo, error) {
	handled, err := videoSet(ctx, s.db, handledSQL, claim.seriesID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, syncReadTime)
	defer cancel()
	_, places, err := s.readPlaylist(ctx, use, claim.playlistID, handled)
	if err != nil {
		return nil, err
	}
	if len(places) == 0 {
		// A playlist that had lessons and is empty now is not believed (FR-016).
		return nil, &youtube.Error{Call: "playlistItems", Outcome: youtube.Unavailable}
	}
	return places, nil
}

const (
	handledSQL = `SELECT youtube_video_id FROM series_videos WHERE series_id = $1::uuid AND handled`
	// inUseSQL looks at the lessons as they are now, because an admin can give a
	// lesson another video. One that shows our film still has the video it showed
	// before (spec 005, FR-023).
	inUseSQL = `SELECT DISTINCT COALESCE(youtube_video_id, previous_youtube_video_id) FROM items
		 WHERE series_id = $1::uuid AND deleted_at IS NULL AND COALESCE(youtube_video_id, previous_youtube_video_id) IS NOT NULL`
)

func videoSet(ctx context.Context, db querier, query, seriesID string) (map[string]bool, error) {
	ids, err := collect(ctx, db, pgx.RowTo[string], query, seriesID)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set, nil
}

// claimedSeries is the locked row of a series that was read.
type claimedSeries struct {
	// synced is false when an admin turned the sync off or deleted the series in
	// the meantime.
	synced, fromEnd bool
	status          string
}

// lockClaimed locks the series, and refuses when somebody took the claim over:
// this reading took too long, and a newer one may be stored already.
func lockClaimed(ctx context.Context, tx pgx.Tx, claim syncClaim) (claimedSeries, error) {
	var series claimedSeries
	err := tx.QueryRow(ctx, `SELECT sync_enabled AND deleted_at IS NULL, sync_from_end, status
		FROM series WHERE id = $1::uuid AND sync_claim = $2::uuid FOR UPDATE`, claim.seriesID, claim.claim).Scan(
		&series.synced, &series.fromEnd, &series.status)
	if errors.Is(err, pgx.ErrNoRows) {
		return series, ErrSyncRunning
	}
	if err != nil {
		return series, fmt.Errorf("locking the synced series: %w", err)
	}
	return series, nil
}

// storeReading writes the difference between a complete reading and the site,
// in one transaction (research R5).
func (s *Service) storeReading(ctx context.Context, actor Actor, claim syncClaim, places []playlistVideo) (SyncResult, error) {
	var result SyncResult
	err := s.write(ctx, func(tx pgx.Tx) error {
		result = SyncResult{}
		now := s.now()
		series, err := lockClaimed(ctx, tx, claim)
		if err != nil {
			return err
		}
		if !series.synced {
			_, err := tx.Exec(ctx, freeSeriesSQL, claim.seriesID, claim.claim)
			return err
		}
		var firstMiss bool
		if result, firstMiss, err = s.storePlaylist(ctx, tx, claim.seriesID, series, places, now); err != nil {
			return err
		}
		followed, err := s.followVideos(ctx, tx, youTubeSync, claim.seriesID, false, now)
		if err != nil {
			return err
		}
		result.Hidden, result.Updated = followed.hidden, followed.marked

		next := s.syncEvery(series.status)
		if firstMiss {
			// The second look decides, so it does not wait six hours.
			next = s.syncInterval
		}
		if _, err := tx.Exec(ctx, `
			UPDATE series SET sync_claim = NULL, sync_claim_until = NULL, last_synced_at = $2, sync_next_at = $3,
			       sync_failed_at = NULL, sync_problem = NULL WHERE id = $1::uuid`, claim.seriesID, now, now.Add(next)); err != nil {
			return fmt.Errorf("finishing the sync: %w", err)
		}
		if result.Added+result.Hidden+result.Updated == 0 {
			return nil
		}
		return s.audit(ctx, tx, actor, "SERIES_SYNCED", "SERIES", claim.seriesID, 0, map[string]any{
			"added": result.Added, "hidden": result.Hidden, "updated": result.Updated, "left_out": result.LeftOut,
		})
	})
	if err != nil {
		return SyncResult{}, err
	}
	return result, nil
}

// storePlaylist writes what the playlist has now: new lessons, the videos that
// make none, and which ones are missing. It is true when one is missing for the
// first time.
func (s *Service) storePlaylist(ctx context.Context, tx pgx.Tx, seriesID string, series claimedSeries, places []playlistVideo, now time.Time) (SyncResult, bool, error) {
	var result SyncResult
	here, added, err := s.compare(ctx, tx, seriesID, places)
	if err != nil {
		return result, false, err
	}
	for _, place := range here {
		if place.leftOut != "" {
			result.LeftOut++
		}
	}
	if len(added) > 0 {
		first, err := one(ctx, tx, pgx.RowTo[int],
			`SELECT COALESCE(max(number), 0) + 1 FROM items WHERE series_id = $1::uuid AND deleted_at IS NULL`, seriesID)
		if err != nil {
			return result, false, err
		}
		if _, err := s.addLessons(ctx, tx, youTubeSync, seriesID, first, lessonsOf(added, series.fromEnd), now); err != nil {
			return result, false, err
		}
		result.Added = len(added)
	}
	if err := storePlaces(ctx, tx, seriesID, here, true, now); err != nil {
		return result, false, err
	}
	firstMiss, err := s.storeAbsence(ctx, tx, seriesID, here, now)
	return result, firstMiss, err
}

// compare gives the videos that are in the playlist, each once and with its
// state for this series, and those of them that become lessons now.
func (s *Service) compare(ctx context.Context, tx pgx.Tx, seriesID string, places []playlistVideo) (here, added []playlistVideo, err error) {
	handled, err := videoSet(ctx, tx, handledSQL, seriesID)
	if err != nil {
		return nil, nil, err
	}
	inUse, err := videoSet(ctx, tx, inUseSQL, seriesID)
	if err != nil {
		return nil, nil, err
	}
	// An import always leaves a row. Without any, 0004 was taken back and run
	// again, and nobody knows any more which videos had a lesson that an admin
	// deleted. So this reading only remembers what the playlist has.
	remembers, err := exists(ctx, tx, `SELECT 1 FROM series_videos WHERE series_id = $1::uuid`, seriesID)
	if err != nil {
		return nil, nil, err
	}
	for _, place := range places {
		id := place.entry.VideoID
		switch {
		case place.leftOut == LeftOutRepeated:
			continue
		case handled[id] && !place.entry.Available:
			// Private or deleted: in the list, and gone for everybody.
			continue
		case handled[id], inUse[id] && place.entry.Available:
			// It has had its lesson, or an admin added it by its link. Whatever
			// became of that lesson, there is no second one (FR-012).
			place.leftOut = ""
		case place.leftOut == "" && remembers:
			added = append(added, place)
		}
		here = append(here, place)
	}
	return here, added, nil
}

// storeAbsence notes which videos a complete reading did not have, and forgets
// those that never were lessons. It is true when a video is missing for the
// first time.
//
// A video that the playlist shows again is looked at soon by the daily check,
// which may have found it private: both have to agree before it is back.
func (s *Service) storeAbsence(ctx context.Context, tx pgx.Tx, seriesID string, here []playlistVideo, now time.Time) (bool, error) {
	ids := make([]string, 0, len(here))
	for _, place := range here {
		ids = append(ids, place.entry.VideoID)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM series_videos WHERE series_id = $1::uuid AND NOT handled AND youtube_video_id <> ALL($2)`,
		seriesID, ids); err != nil {
		return false, fmt.Errorf("forgetting videos that left the playlist: %w", err)
	}
	missing, err := collect(ctx, tx, pgx.RowTo[bool], `
		UPDATE series_videos SET missing_since = COALESCE(missing_since, $3), gone = gone OR COALESCE(missing_since <= $4, false)
		 WHERE series_id = $1::uuid AND handled AND NOT chosen_by_admin AND youtube_video_id <> ALL($2) RETURNING NOT gone
	`, seriesID, ids, now, now.Add(-s.betweenLooks()))
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE youtube_videos SET check_next_at = $2
		WHERE youtube_video_id = ANY($1) AND missing_since IS NOT NULL AND check_next_at > $2`, ids, now); err != nil {
		return false, fmt.Errorf("looking at videos that are back: %w", err)
	}
	for _, first := range missing {
		if first {
			return true, nil
		}
	}
	return false, nil
}

// Why the last sync failed (data-model.md).
const (
	syncPlaylistGone = "playlist_gone"
	syncQuota        = "quota"
	syncUnavailable  = "unavailable"
	syncKeyRefused   = "key_refused"
	syncTooLong      = "too_long"
)

func syncProblemOf(err error) string {
	var long *PlaylistTooLongError
	if errors.As(err, &long) {
		return syncTooLong
	}
	switch youtube.OutcomeOf(err) {
	case youtube.NotFound:
		return syncPlaylistGone
	case youtube.Quota:
		return syncQuota
	case youtube.KeyRefused:
		return syncKeyRefused
	}
	return syncUnavailable
}

// storeSyncProblem writes that a sync failed and why, and touches nothing else.
func (s *Service) storeSyncProblem(ctx context.Context, claim syncClaim, failure error) error {
	reason, now := syncProblemOf(failure), s.now()
	next := now.Add(s.syncInterval)
	if reason == syncQuota {
		// Asking again on the same day of YouTube is pointless.
		day, err := youtube.NextDay(now)
		if err != nil {
			return err
		}
		next = day
	}
	// The time of the caller may be over, and the next one still has to know.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.db.Exec(ctx, `
		UPDATE series SET sync_claim = NULL, sync_claim_until = NULL,
		       sync_problem = CASE WHEN sync_enabled THEN $3 END,
		       sync_failed_at = CASE WHEN sync_enabled THEN COALESCE(sync_failed_at, $4) END,
		       sync_next_at = CASE WHEN sync_enabled THEN $5::timestamptz END
		 WHERE id = $1::uuid AND sync_claim = $2::uuid
	`, claim.seriesID, claim.claim, reason, now, next); err != nil {
		return fmt.Errorf("storing why the sync failed: %w", err)
	}
	return nil
}
