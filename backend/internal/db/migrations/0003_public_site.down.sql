-- Reverts 0003_public_site. The schedule and the four settings are lost; no
-- content row changes.

DROP VIEW IF EXISTS public.public_items;
DROP VIEW IF EXISTS public.public_series;

DROP INDEX IF EXISTS public.items_search_text;
DROP INDEX IF EXISTS public.series_search_text;
ALTER TABLE public.items DROP COLUMN search_title, DROP COLUMN search_text;
ALTER TABLE public.series DROP COLUMN search_title, DROP COLUMN search_text;
DROP FUNCTION IF EXISTS public.arabic_normalize(text);
DROP EXTENSION IF EXISTS pg_trgm;

DROP TABLE IF EXISTS public.schedule_entries;

ALTER TABLE public.site_settings
    DROP COLUMN mosque_name,
    DROP COLUMN mosque_address,
    DROP COLUMN mosque_map_url,
    DROP COLUMN sheikh_role_line;
