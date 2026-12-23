/**
 * The single source of the site's identity (`BR-G7`, constitution VIII).
 *
 * The sheikh's name, the mosque line, the site name and the channel links live here and nowhere
 * else, so a second sheikh can run the same code with
 * other values. The admins edit them in `site_settings`: a server component reads them with
 * `getSite()`, a client component with `useSite()`. The values here are only the defaults for when
 * the API does not answer, such as while building: each comes from a `SITE_*` environment variable
 * (inlined at build time by `next.config.mjs`) and falls back to the default in
 * `specs/001-foundation-shell/data-model.md`. The public origin stays here for good.
 *
 * A channel link with no URL is `null`, and the link is hidden wherever it would appear.
 */

/** An environment value, or the default when it is unset or blank. */
function text(value: string | undefined, fallback: string): string {
  const trimmed = value?.trim();
  return trimmed ? trimmed : fallback;
}

/** An optional value: `null` (hidden) when unset or blank. */
function optional(value: string | undefined): string | null {
  const trimmed = value?.trim();
  return trimmed ? trimmed : null;
}

export type SiteChannels = {
  youtube: string | null;
  facebook: string | null;
  telegram: string | null;
  telegramBot: string | null;
};

export type SiteConfig = {
  /** The public origin, used for metadata, the sitemap and robots.txt. */
  url: string;
  /** Page titles and metadata. */
  name: string;
  /** Header (desktop), footer, menu. */
  sheikhName: string;
  /** Mobile header, admin sidebar. */
  sheikhShortName: string;
  /** Menu and footer. */
  mosqueLine: string;
  /** Under a lesson; `null` (left out) until an admin fills it. */
  mosqueName: string | null;
  /** Footer and the about page; a `null` link is hidden. */
  channels: SiteChannels;
};

export const siteConfig: SiteConfig = {
  url: text(process.env.SITE_URL, "https://alshimy.com").replace(/\/$/, ""),
  name: text(process.env.SITE_NAME, "موقع الشيخ أحمد بن علي الشيمي"),
  sheikhName: text(process.env.SITE_SHEIKH_NAME, "الشيخ أحمد بن علي الشيمي"),
  sheikhShortName: text(process.env.SITE_SHEIKH_SHORT_NAME, "الشيخ الشيمي"),
  mosqueLine: text(process.env.SITE_MOSQUE_LINE, "دروس ومحاضرات مسجد الدفراوي"),
  mosqueName: null,
  channels: {
    youtube: optional(process.env.SITE_YOUTUBE_URL),
    facebook: optional(process.env.SITE_FACEBOOK_URL),
    telegram: optional(process.env.SITE_TELEGRAM_URL),
    telegramBot: optional(process.env.SITE_TELEGRAM_BOT_URL),
  },
};

/** What the admins write, of the public answer of `GET /api/v1/site-settings`. */
export type PublicSettings = {
  site_name: string;
  sheikh_name: string;
  sheikh_short_name: string;
  mosque_line: string;
  mosque_name: string | null;
  youtube_url: string | null;
  facebook_url: string | null;
  telegram_url: string | null;
  telegram_bot_url: string | null;
};

/** The stored settings as the pages use them. A link an admin removed stays hidden: it does not fall back. */
export function siteFromSettings(settings: PublicSettings): SiteConfig {
  return {
    url: siteConfig.url,
    name: text(settings.site_name, siteConfig.name),
    sheikhName: text(settings.sheikh_name, siteConfig.sheikhName),
    sheikhShortName: text(settings.sheikh_short_name, siteConfig.sheikhShortName),
    mosqueLine: text(settings.mosque_line, siteConfig.mosqueLine),
    mosqueName: optional(settings.mosque_name ?? undefined),
    channels: {
      youtube: optional(settings.youtube_url ?? undefined),
      facebook: optional(settings.facebook_url ?? undefined),
      telegram: optional(settings.telegram_url ?? undefined),
      telegramBot: optional(settings.telegram_bot_url ?? undefined),
    },
  };
}
