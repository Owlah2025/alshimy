-- Reverts 0004_youtube. The memory of the playlists, the lengths of the videos,
-- manual streams and announcements are lost. Lessons stay, also imported ones;
-- a lesson hidden because its video is gone stays hidden.
--
-- An imported series keeps its playlist and whether its sync is on, so the up
-- lets the sync go on. Its first reading then makes no lessons, because the
-- memory of the deleted ones is lost: videos that were added to the playlist in
-- the meantime have to be added by their links.

DROP VIEW IF EXISTS public.public_promos;

CREATE OR REPLACE VIEW public.public_items AS
SELECT i.id,
       i.series_id,
       i.number,
       i.item_type_id,
       COALESCE(i.category_id, s.category_id) AS category_id,
       i.title,
       i.slug,
       i.description,
       i.recorded_at,
       i.duration_sec,
       i.video_source,
       i.youtube_video_id,
       i.audio_asset_id,
       i.published_at,
       i.updated_at,
       i.search_title,
       i.search_text
  FROM public.items i
  LEFT JOIN public.public_series s ON s.id = i.series_id
 WHERE i.state = 'published'
   AND i.deleted_at IS NULL
   AND (i.series_id IS NULL OR s.id IS NOT NULL);

DROP TABLE IF EXISTS public.youtube_usage;
DROP TABLE IF EXISTS public.promos;
DROP TABLE IF EXISTS public.live_overrides;
DROP TABLE IF EXISTS public.youtube_live;
DROP TABLE IF EXISTS public.youtube_videos;
DROP TABLE IF EXISTS public.series_videos;

DROP INDEX IF EXISTS public.items_hidden_by_check;
DROP INDEX IF EXISTS public.items_youtube_video;
ALTER TABLE public.items DROP COLUMN review_reason, DROP COLUMN video_gone, DROP COLUMN hidden_by_check_at;
-- Before 0004 nothing wrote this column, so every row had false.
UPDATE public.items SET locally_edited = false;

DROP INDEX IF EXISTS public.series_sync_due;
DROP INDEX IF EXISTS public.series_playlist_live;
ALTER TABLE public.series
    DROP CONSTRAINT series_playlist_id_format,
    DROP CONSTRAINT series_sync_needs_playlist,
    DROP COLUMN sync_from_end,
    DROP COLUMN sync_next_at,
    DROP COLUMN sync_claim,
    DROP COLUMN sync_claim_until,
    DROP COLUMN sync_failed_at,
    DROP COLUMN sync_problem,
    DROP COLUMN missing_held_at;
