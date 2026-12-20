/**
 * The single source of the site's identity (`BR-G7`, constitution VIII).
 *
 * The sheikh's name, the mosque line, the site name and the channel links live here and nowhere
 * else: components read them only from this module, so a second sheikh can run the same code with
 * other values. Each value comes from a `SITE_*` environment variable (inlined at build time by
 * `next.config.mjs`) and falls back to the default in `specs/001-foundation-shell/data-model.md`.
 * Spec 002 moves them into the admin-editable `site_settings` table.
 *
 * A channel link with no URL is `null`, and the link is hidden wherever it would appear.
 */

/** An environment value, or the default when it is unset or blank. */
function text(value: string | undefined, fallback: string): string {
  const trimmed = value?.trim();
  return trimmed ? trimmed : fallback;
}

/** An optional link: `null` (hidden) when unset or blank. */
function link(value: string | undefined): string | null {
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
  /** Footer and the about page; a `null` link is hidden. */
  channels: SiteChannels;
};

export const siteConfig: SiteConfig = {
  url: text(process.env.SITE_URL, "https://alshimy.com").replace(/\/$/, ""),
  name: text(process.env.SITE_NAME, "موقع الشيخ أحمد بن علي الشيمي"),
  sheikhName: text(process.env.SITE_SHEIKH_NAME, "الشيخ أحمد بن علي الشيمي"),
  sheikhShortName: text(process.env.SITE_SHEIKH_SHORT_NAME, "الشيخ الشيمي"),
  mosqueLine: text(process.env.SITE_MOSQUE_LINE, "دروس ومحاضرات مسجد الدفراوي"),
  channels: {
    youtube: link(process.env.SITE_YOUTUBE_URL),
    facebook: link(process.env.SITE_FACEBOOK_URL),
    telegram: link(process.env.SITE_TELEGRAM_URL),
    telegramBot: link(process.env.SITE_TELEGRAM_BOT_URL),
  },
};
