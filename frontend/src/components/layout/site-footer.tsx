import Link from "next/link";
import { Container } from "@/components/layout/container";
import type { SiteChannels } from "@/config/site";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

const labels = strings.layout.footer;

/** The official channels, in the prototype's order; a channel with no URL is left out. */
export function channelLinks(channels: SiteChannels): { label: string; href: string }[] {
  const all: [string, string | null][] = [
    [labels.youtube, channels.youtube],
    [labels.facebook, channels.facebook],
    [labels.telegram, channels.telegram],
    [labels.telegramBot, channels.telegramBot],
  ];
  return all.filter((entry): entry is [string, string] => Boolean(entry[1])).map(([label, href]) => ({ label, href }));
}

/** Site links of the desktop footer that lead to a route this build has. */
const siteLinks = [
  { label: strings.layout.items.series, href: "/series" },
  { label: strings.layout.items.qa, href: "/qa" },
  { label: strings.layout.items.schedule, href: "/schedule" },
  { label: labels.privacy, href: "/privacy" },
];

const linkClass =
  "text-sh-gold-300 hover:text-sh-ivory focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300 rounded-sm";

/**
 * The footer on the pattern band. Below 1024px it is the Main artboard's: the sheikh's name and the
 * channel links. At 1024px and wider it is the HomeDesktop artboard's three columns: name and
 * mosque line, the site links, and the official channels. A channel with no URL in the site
 * settings is hidden, and so is the channels column when none has one. Both forms lead to «الخصوصية»
 * (spec 004, FR-038).
 */
export async function SiteFooter() {
  const site = await getSite();
  const channels = channelLinks(site.channels);

  return (
    <footer className="bg-pattern text-on-navy-muted" data-testid="site-footer">
      <div className="px-4 py-5 text-caption lg:hidden">
        <div className="font-display text-xl font-bold text-white">{site.sheikhName}</div>
        <div className="mt-2.5 flex flex-wrap gap-4">
          {channels.map((channel) => (
            <a key={channel.label} href={channel.href} className={linkClass} rel="noopener noreferrer">
              {channel.label}
            </a>
          ))}
          <Link href="/privacy" className={linkClass}>
            {labels.privacy}
          </Link>
        </div>
      </div>

      <Container className="hidden flex-wrap justify-between gap-10 py-10 sm:px-6 lg:flex">
        <div className="flex-[1_1_280px]">
          <div className="font-display text-[26px] font-bold text-white">{site.sheikhName}</div>
          <p className="mt-2 text-small leading-[1.8]">{site.mosqueLine}.</p>
        </div>
        <div className="flex flex-[1_1_160px] flex-col gap-2 text-small">
          <span className="font-semibold text-white">{labels.site}</span>
          {siteLinks.map((link) => (
            <Link key={link.href} href={link.href} className={linkClass}>
              {link.label}
            </Link>
          ))}
        </div>
        {channels.length > 0 ? (
          <div className="flex flex-[1_1_160px] flex-col gap-2 text-small">
            <span className="font-semibold text-white">{labels.channels}</span>
            {channels.map((channel) => (
              <a key={channel.label} href={channel.href} className={linkClass} rel="noopener noreferrer">
                {channel.label}
              </a>
            ))}
          </div>
        ) : null}
      </Container>
    </footer>
  );
}
