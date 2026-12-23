-- 0003_public_site (spec 003, data-model.md): what the public site reads.
--
-- Two views hold the only definition of "public" (research R1), search columns
-- make Arabic spelling differences disappear (research R6), and the weekly
-- schedule gets its table. The new settings columns start empty: a mosque's
-- name, address or link is never written by a migration (constitution VI).
--
-- Runs as one implicit transaction and changes no existing value.

-- ---------------------------------------------------------------------------
-- Search.
-- ---------------------------------------------------------------------------

CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;

-- One spelling for every way of writing the same word. The character class
-- names its ranges: [[:alnum:]] depends on the locale of the database, and
-- under "C" it removes every Arabic letter.
CREATE FUNCTION public.arabic_normalize(value text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$
    SELECT btrim(
        regexp_replace(
            translate(
                -- Diacritics, Quranic marks, tatweel and invisible direction
                -- marks sit inside words, so they go without leaving a space.
                regexp_replace(
                    lower(normalize(value, NFKC)),
                    '[ؐ-ؚـً-ٰٟۖ-ۭ࣓-ࣿ​-‏‪-‮⁠-⁩﻿]',
                    '', 'g'
                ),
                'أإآٱةى٠١٢٣٤٥٦٧٨٩۰۱۲۳۴۵۶۷۸۹',
                'ااااهي01234567890123456789'
            ),
            '[^0-9a-zء-يٱ-ۓ]+', ' ', 'g'
        )
    )
$$;

ALTER TABLE public.series
    ADD COLUMN search_title text GENERATED ALWAYS AS (public.arabic_normalize(title)) STORED NOT NULL,
    ADD COLUMN search_text text GENERATED ALWAYS AS (public.arabic_normalize(title || ' ' || description)) STORED NOT NULL;
ALTER TABLE public.items
    ADD COLUMN search_title text GENERATED ALWAYS AS (public.arabic_normalize(title)) STORED NOT NULL,
    ADD COLUMN search_text text GENERATED ALWAYS AS (public.arabic_normalize(title || ' ' || description)) STORED NOT NULL;

CREATE INDEX series_search_text ON public.series USING gin (search_text public.gin_trgm_ops);
CREATE INDEX items_search_text ON public.items USING gin (search_text public.gin_trgm_ops);

-- ---------------------------------------------------------------------------
-- What is public. The public code reads content only through these two views;
-- they have no state, reason, version, deletion or admin column to leak.
-- ---------------------------------------------------------------------------

CREATE VIEW public.public_series AS
SELECT id,
       title,
       slug,
       description,
       category_id,
       cover_asset_id,
       matn_asset_id,
       status,
       award_type,
       published_at,
       updated_at,
       search_title,
       search_text
  FROM public.series
 WHERE state = 'published'
   AND deleted_at IS NULL;

-- A lesson needs a public series as well as its own state: hiding a series
-- leaves its lessons 'published' in their own rows.
CREATE VIEW public.public_items AS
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

-- ---------------------------------------------------------------------------
-- The weekly schedule (BR-SC1). The mosque is in site_settings.
-- ---------------------------------------------------------------------------

CREATE TABLE public.schedule_entries (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    -- 1 = Saturday … 7 = Friday, the order of the week on the page.
    weekday smallint NOT NULL,
    -- Lessons follow the prayers, so the time is a text: «بعد المغرب».
    time_text text NOT NULL,
    title text NOT NULL,
    series_id uuid REFERENCES public.series (id) ON DELETE SET NULL,
    note text DEFAULT '' NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    active boolean DEFAULT true NOT NULL,
    notice text,
    -- The last day, in Cairo, on which the notice shows.
    notice_until date,
    cancelled boolean DEFAULT false NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_by uuid REFERENCES public.accounts (id),
    updated_by uuid REFERENCES public.accounts (id),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT schedule_entries_weekday_known CHECK (weekday BETWEEN 1 AND 7),
    CONSTRAINT schedule_entries_time_present CHECK (length(btrim(time_text)) BETWEEN 1 AND 40),
    CONSTRAINT schedule_entries_title_present CHECK (length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT schedule_entries_note_length CHECK (length(note) <= 120),
    CONSTRAINT schedule_entries_notice_length CHECK (notice IS NULL OR length(btrim(notice)) BETWEEN 1 AND 300),
    CONSTRAINT schedule_entries_notice_has_end CHECK ((notice IS NULL) = (notice_until IS NULL)),
    CONSTRAINT schedule_entries_cancelled_has_notice CHECK (NOT cancelled OR notice IS NOT NULL),
    CONSTRAINT schedule_entries_version_positive CHECK (version >= 1)
);

-- ---------------------------------------------------------------------------
-- Site settings: empty until an admin fills them, and hidden while empty.
-- ---------------------------------------------------------------------------

ALTER TABLE public.site_settings
    ADD COLUMN mosque_name text DEFAULT '' NOT NULL,
    ADD COLUMN mosque_address text DEFAULT '' NOT NULL,
    ADD COLUMN mosque_map_url text,
    ADD COLUMN sheikh_role_line text DEFAULT '' NOT NULL,
    ADD CONSTRAINT site_settings_mosque_name_length CHECK (length(mosque_name) <= 200),
    ADD CONSTRAINT site_settings_mosque_address_length CHECK (length(mosque_address) <= 300),
    ADD CONSTRAINT site_settings_mosque_map_https CHECK (mosque_map_url IS NULL OR mosque_map_url ~ '^https://[^\s]+$'),
    ADD CONSTRAINT site_settings_role_line_length CHECK (length(sheikh_role_line) <= 200);
