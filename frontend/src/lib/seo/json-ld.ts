import type { SiteConfig } from "@/config/site";
import type { PublicItem, SeriesHeader } from "@/lib/api/public-types";
import { absoluteUrl } from "../public-links";
import { DEFAULT_IMAGE, excerpt } from "./metadata";

/** Structured data for search engines (spec 003, research R13). */
type Thing = { "@type": string; [field: string]: unknown };

/**
 * The text of a `<script type="application/ld+json">`. Titles are typed by people, so `<` is written as
 * an escape and nothing in them can end the script. A field without a value is left out.
 */
export function jsonLd(thing: Thing): string {
  const text = JSON.stringify({ "@context": "https://schema.org", ...thing }, (_, value: unknown) =>
    value === null || value === "" ? undefined : value,
  );
  return text.replace(/</g, "\\u003c");
}

/** 2535 seconds → PT2535S. */
const isoDuration = (seconds: number | null) => (seconds === null ? null : `PT${seconds}S`);

const teacher = (site: SiteConfig): Thing => ({ "@type": "Person", name: site.sheikhName });

/** A lesson or a standalone item: a video when there is one, else a sound, else nothing. */
export function recordingData(site: SiteConfig, item: PublicItem): Thing | null {
  const common = {
    name: item.title,
    description: excerpt(item.description) || item.title,
    uploadDate: item.recorded_at,
    duration: isoDuration(item.duration_sec),
    creator: teacher(site),
    inLanguage: "ar",
  };
  if (item.video) {
    return {
      "@type": "VideoObject",
      ...common,
      thumbnailUrl: item.share_image_url ?? absoluteUrl(DEFAULT_IMAGE.url),
      // Google asks for the file itself where it can be fetched, and takes the list of a film (M3U8); else for a player.
      ...(item.video.source === "own"
        ? { contentUrl: item.video.url, duration: isoDuration(item.video.duration_sec) }
        : { embedUrl: `https://www.youtube-nocookie.com/embed/${item.video.youtube_id}` }),
    };
  }
  if (item.audio) {
    return { "@type": "AudioObject", ...common, contentUrl: item.audio.url, encodingFormat: item.audio.content_type };
  }
  return null;
}

export function seriesData(site: SiteConfig, series: SeriesHeader, path: string): Thing {
  return {
    "@type": "CreativeWorkSeries",
    name: series.title,
    description: excerpt(series.description),
    url: absoluteUrl(path),
    about: series.category.name,
    creator: teacher(site),
    inLanguage: "ar",
  };
}

/** The way to a page, from its section down to itself. */
export function breadcrumbData(steps: { name: string; path: string }[]): Thing {
  return {
    "@type": "BreadcrumbList",
    itemListElement: steps.map(({ name, path }, index) => ({
      "@type": "ListItem",
      position: index + 1,
      name,
      item: absoluteUrl(path),
    })),
  };
}
