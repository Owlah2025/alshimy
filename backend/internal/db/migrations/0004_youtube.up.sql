-- 0004_youtube (spec 004, data-model.md): importing playlists and keeping them
-- up to date, the live stream, and announcements.
--
-- Runs as one implicit transaction. In existing rows it changes
-- items.locally_edited, and after a down also series.sync_next_at. It writes one
-- empty row, youtube_live.

-- ---------------------------------------------------------------------------
-- Series: when and how a playlist is synced.
-- ---------------------------------------------------------------------------

ALTER TABLE public.series
    -- New videos are added at the start of the playlist.
    ADD COLUMN sync_from_end boolean DEFAULT false NOT NULL,
    ADD COLUMN sync_next_at timestamp with time zone,
    -- Who is syncing now, and until when that is believed.
    ADD COLUMN sync_claim uuid,
    ADD COLUMN sync_claim_until timestamp with time zone,
    -- The first failure since last_synced_at, which is the last good sync.
    ADD COLUMN sync_failed_at timestamp with time zone,
    ADD COLUMN sync_problem text,
    -- Since when the brake holds: more than half of the lessons would be hidden.
    ADD COLUMN missing_held_at timestamp with time zone,
    ADD CONSTRAINT series_playlist_id_format CHECK (youtube_playlist_id IS NULL OR youtube_playlist_id ~ '^[A-Za-z0-9_-]{12,64}$'),
    ADD CONSTRAINT series_sync_needs_playlist CHECK (NOT sync_enabled OR youtube_playlist_id IS NOT NULL),
    ADD CONSTRAINT series_sync_next_needs_sync CHECK (sync_next_at IS NULL OR sync_enabled),
    ADD CONSTRAINT series_sync_claim_has_end CHECK ((sync_claim IS NULL) = (sync_claim_until IS NULL)),
    ADD CONSTRAINT series_sync_problem_since CHECK ((sync_problem IS NULL) = (sync_failed_at IS NULL)),
    ADD CONSTRAINT series_sync_problem_known CHECK (
        sync_problem IS NULL OR sync_problem IN ('playlist_gone', 'quota', 'unavailable', 'key_refused', 'too_long')
    );
-- One playlist is one series. A deleted series does not count, so its playlist
-- can be imported again.
CREATE UNIQUE INDEX series_playlist_live ON public.series (youtube_playlist_id) WHERE youtube_playlist_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX series_sync_due ON public.series (sync_next_at) WHERE sync_next_at IS NOT NULL;

-- Before 0004 nothing switched the sync on, so this finds a series only when 0004
-- was here before and was taken back. Its sync goes on, and is due now. Without a
-- time it would never run again, and still look switched on.
UPDATE public.series SET sync_next_at = now() WHERE sync_enabled;

-- ---------------------------------------------------------------------------
-- Lessons: what an admin has to look at.
-- ---------------------------------------------------------------------------

ALTER TABLE public.items
    ADD COLUMN review_reason text,
    -- This lesson was hidden or marked because its video is gone.
    ADD COLUMN video_gone boolean DEFAULT false NOT NULL,
    -- When the daily check last hid this lesson by itself: one run of it may
    -- hide only a few.
    ADD COLUMN hidden_by_check_at timestamp with time zone,
    ADD CONSTRAINT items_review_reason_known CHECK (
        review_reason IS NULL OR review_reason IN ('video_gone', 'video_back', 'not_embeddable')
    ),
    ADD CONSTRAINT items_video_gone_needs_video CHECK (NOT video_gone OR youtube_video_id IS NOT NULL);
CREATE INDEX items_youtube_video ON public.items (youtube_video_id) WHERE youtube_video_id IS NOT NULL;
CREATE INDEX items_hidden_by_check ON public.items (hidden_by_check_at) WHERE hidden_by_check_at IS NOT NULL;

-- Every lesson that exists was typed by an admin, so its title and description
-- never follow YouTube.
UPDATE public.items SET locally_edited = true;

-- ---------------------------------------------------------------------------
-- The videos of a playlist, and facts about the videos in use.
-- ---------------------------------------------------------------------------

-- One row for each video an imported playlist has or had. It outlives the
-- lesson, so a lesson that was deleted does not come back. It does not name the
-- lesson: which lessons use the video is looked up each time.
CREATE TABLE public.series_videos (
    series_id uuid NOT NULL REFERENCES public.series (id) ON DELETE CASCADE,
    youtube_video_id text NOT NULL,
    handled boolean NOT NULL,
    left_out text,
    -- Only for a video that is left out, for the admin's list.
    title text,
    "position" integer NOT NULL,
    missing_since timestamp with time zone,
    gone boolean DEFAULT false NOT NULL,
    -- An admin gave a lesson this video after it had left the playlist, so its
    -- absence means nothing.
    chosen_by_admin boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    read_at timestamp with time zone DEFAULT now() NOT NULL,
    PRIMARY KEY (series_id, youtube_video_id),
    CONSTRAINT series_videos_id_format CHECK (youtube_video_id ~ '^[A-Za-z0-9_-]{11}$'),
    CONSTRAINT series_videos_handled_or_left_out CHECK (handled = (left_out IS NULL)),
    CONSTRAINT series_videos_left_out_known CHECK (
        left_out IS NULL OR left_out IN ('private', 'deleted', 'unlisted', 'not_embeddable', 'processing', 'live')
    ),
    CONSTRAINT series_videos_title_only_left_out CHECK (title IS NULL OR (left_out IS NOT NULL AND length(title) <= 200)),
    CONSTRAINT series_videos_position_whole CHECK ("position" >= 0),
    CONSTRAINT series_videos_gone_was_missing CHECK (NOT gone OR missing_since IS NOT NULL)
);

-- One row for each video that a lesson uses. No reference: a lesson may get a
-- video before anyone has asked YouTube about it.
CREATE TABLE public.youtube_videos (
    youtube_video_id text PRIMARY KEY,
    -- Null while unknown, for a stream, and when the video is gone.
    duration_sec integer,
    embeddable boolean,
    missing_since timestamp with time zone,
    gone boolean DEFAULT false NOT NULL,
    checked_at timestamp with time zone,
    check_next_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT youtube_videos_id_format CHECK (youtube_video_id ~ '^[A-Za-z0-9_-]{11}$'),
    CONSTRAINT youtube_videos_duration_positive CHECK (duration_sec IS NULL OR duration_sec > 0),
    CONSTRAINT youtube_videos_gone_was_missing CHECK (NOT gone OR (missing_since IS NOT NULL AND duration_sec IS NULL))
);
CREATE INDEX youtube_videos_due ON public.youtube_videos (check_next_at);

-- The length of the sound wins; a lesson without one has its video's length.
-- Nothing else that is new here reaches the public pages.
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
       COALESCE(i.duration_sec, v.duration_sec) AS duration_sec,
       i.video_source,
       i.youtube_video_id,
       i.audio_asset_id,
       i.published_at,
       i.updated_at,
       i.search_title,
       i.search_text
  FROM public.items i
  LEFT JOIN public.public_series s ON s.id = i.series_id
  LEFT JOIN public.youtube_videos v ON v.youtube_video_id = i.youtube_video_id
 WHERE i.state = 'published'
   AND i.deleted_at IS NULL
   AND (i.series_id IS NULL OR s.id IS NOT NULL);

-- ---------------------------------------------------------------------------
-- Live.
-- ---------------------------------------------------------------------------

CREATE TABLE public.youtube_live (
    id smallint DEFAULT 1 PRIMARY KEY,
    -- The link of the settings that the channel was found with.
    channel_link text,
    channel_id text,
    channel_title text,
    uploads_playlist_id text,
    channel_problem text,
    channel_checked_at timestamp with time zone,
    -- Announced streams, the nearest start first.
    waiting_video_ids text[] DEFAULT '{}' NOT NULL,
    video_id text,
    title text,
    started_at timestamp with time zone,
    viewers integer,
    embeddable boolean,
    checked_at timestamp with time zone,
    failed_at timestamp with time zone,
    problem text,
    check_next_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT youtube_live_one_row CHECK (id = 1),
    CONSTRAINT youtube_live_channel_whole CHECK (
        (channel_id IS NULL) = (channel_title IS NULL) AND (channel_id IS NULL) = (uploads_playlist_id IS NULL)
    ),
    CONSTRAINT youtube_live_channel_problem_known CHECK (
        channel_problem IS NULL OR channel_problem IN ('no_link', 'link_not_understood', 'channel_not_found')
    ),
    CONSTRAINT youtube_live_waiting_few CHECK (cardinality(waiting_video_ids) <= 10),
    CONSTRAINT youtube_live_video_id_format CHECK (video_id IS NULL OR video_id ~ '^[A-Za-z0-9_-]{11}$'),
    CONSTRAINT youtube_live_stream_whole CHECK (
        (video_id IS NULL) = (title IS NULL) AND (video_id IS NULL) = (started_at IS NULL)
        AND (video_id IS NOT NULL OR (viewers IS NULL AND embeddable IS NULL))
    ),
    CONSTRAINT youtube_live_viewers_whole CHECK (viewers IS NULL OR viewers >= 0),
    CONSTRAINT youtube_live_problem_since CHECK ((problem IS NULL) = (failed_at IS NULL))
);
INSERT INTO public.youtube_live (id) VALUES (1);

CREATE TABLE public.live_overrides (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    platform text NOT NULL,
    url text NOT NULL,
    youtube_video_id text,
    show_as text NOT NULL,
    title text,
    started_by uuid NOT NULL REFERENCES public.accounts (id),
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    ends_at timestamp with time zone NOT NULL,
    -- Null when a later start found this one over.
    stopped_by uuid REFERENCES public.accounts (id),
    stopped_at timestamp with time zone,
    CONSTRAINT live_overrides_platform_known CHECK (platform IN ('youtube', 'facebook', 'telegram', 'other')),
    CONSTRAINT live_overrides_url_https CHECK (length(url) <= 500 AND url ~ '^https://[^\s]+$'),
    CONSTRAINT live_overrides_youtube_id CHECK (
        (platform = 'youtube') = (youtube_video_id IS NOT NULL)
        AND (youtube_video_id IS NULL OR youtube_video_id ~ '^[A-Za-z0-9_-]{11}$')
    ),
    CONSTRAINT live_overrides_show_as_known CHECK (
        show_as = 'card' OR (show_as = 'player' AND platform IN ('youtube', 'facebook'))
    ),
    CONSTRAINT live_overrides_title_length CHECK (title IS NULL OR length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT live_overrides_ends_after_start CHECK (ends_at > started_at),
    CONSTRAINT live_overrides_stopped_by_has_time CHECK (stopped_by IS NULL OR stopped_at IS NOT NULL)
);
-- At most one that nobody stopped.
CREATE UNIQUE INDEX live_overrides_one_on ON public.live_overrides ((true)) WHERE stopped_at IS NULL;

-- ---------------------------------------------------------------------------
-- Announcements.
-- ---------------------------------------------------------------------------

CREATE TABLE public.promos (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    title text NOT NULL,
    subtitle text DEFAULT '' NOT NULL,
    image_asset_id uuid REFERENCES public.media_asset_versions (id),
    -- A path of this site or an https address, never //host or javascript:.
    link text NOT NULL,
    button_label text DEFAULT '' NOT NULL,
    -- Days in Cairo, both included.
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_by uuid REFERENCES public.accounts (id),
    updated_by uuid REFERENCES public.accounts (id),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT promos_title_present CHECK (length(btrim(title)) BETWEEN 1 AND 120),
    CONSTRAINT promos_subtitle_length CHECK (length(subtitle) <= 300),
    CONSTRAINT promos_link_safe CHECK (length(link) <= 500 AND link ~ '^(https://[^\s\\]+|/([^\s/\\][^\s\\]*)?)$'),
    CONSTRAINT promos_button_label_length CHECK (length(button_label) <= 30),
    CONSTRAINT promos_days_in_order CHECK (ends_on >= starts_on),
    CONSTRAINT promos_version_positive CHECK (version >= 1)
);

CREATE VIEW public.public_promos AS
SELECT id, title, subtitle, image_asset_id, link, button_label, starts_on, ends_on, created_at
  FROM public.promos;

-- ---------------------------------------------------------------------------
-- What was asked of YouTube, by its own day, which begins at midnight in
-- California.
-- ---------------------------------------------------------------------------

CREATE TABLE public.youtube_usage (
    day date PRIMARY KEY,
    units integer DEFAULT 0 NOT NULL,
    CONSTRAINT youtube_usage_units_whole CHECK (units >= 0)
);
