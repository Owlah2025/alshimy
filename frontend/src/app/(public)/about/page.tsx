import type { Metadata } from "next";
import Link from "next/link";
import { Bot, ExternalLink, Facebook, Send, Youtube, type LucideIcon } from "lucide-react";
import { MosqueCard } from "@/components/public/mosque-card";
import { PageMain } from "@/components/public/page-main";
import { PageSection } from "@/components/public/page-section";
import { PatternBand } from "@/components/public/pattern-band";
import type { SiteConfig } from "@/config/site";
import { askSection, isOpen } from "@/components/layout/navigation";
import { readAbout } from "@/lib/api/public";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.about;

export async function generateMetadata(): Promise<Metadata> {
  const [site, { about_text }] = await Promise.all([getSite(), readAbout()]);
  return pageMetadata(site, { title: strings.layout.items.about, path: "/about", description: about_text ?? undefined });
}

type Channel = { name: string; hint: string; href: string; icon: LucideIcon };

/** The official channels, in the artboard's order; one without a link is left out. */
function officialChannels({ channels, sheikhShortName }: SiteConfig): Channel[] {
  const { youtube, facebook, telegram, telegramBot } = strings.layout.footer;
  const all: (Omit<Channel, "href"> & { href: string | null })[] = [
    { name: youtube, hint: words.channels.youtube, href: channels.youtube, icon: Youtube },
    { name: facebook, hint: words.channels.facebook, href: channels.facebook, icon: Facebook },
    { name: telegram, hint: words.channels.telegram, href: channels.telegram, icon: Send },
    { name: words.bot(sheikhShortName), hint: words.channels.telegramBot, href: channels.telegramBot, icon: Bot },
  ];
  return all.filter((channel): channel is Channel => channel.href !== null);
}

/**
 * `/about` (About artboard). What no admin has filled is not there, with its heading (FR-032, FR-040), and
 * the biography is plain text: markup in it shows as it was typed.
 */
export default async function AboutPage() {
  const [site, about] = await Promise.all([getSite(), readAbout()]);
  const channels = officialChannels(site);
  const paragraphs = (about.about_text ?? "").split(/\n\s*\n/).filter((text) => text.trim() !== "");
  return (
    <>
      <PatternBand back={{ href: "/", label: strings.public.back }}>
        <div className="text-center">
          <span
            aria-hidden
            className="mx-auto mt-1 flex size-[84px] items-center justify-center rounded-full border-2 border-sh-gold-500 font-display text-[34px] font-bold text-sh-gold-300"
          >
            {words.letter}
          </span>
          <h1 className="mt-3.5 text-h1 text-white lg:text-display">{site.sheikhName}</h1>
          {about.sheikh_role_line ? <p className="mt-1 text-sm text-on-navy-muted lg:text-base">{about.sheikh_role_line}</p> : null}
        </div>
      </PatternBand>
      <PageMain
        className={cn(
          "flex flex-col gap-5 pt-5",
          paragraphs.length > 0 ? "lg:grid lg:grid-cols-[minmax(0,2fr)_minmax(320px,1fr)] lg:items-start lg:gap-8" : "lg:max-w-[768px]",
        )}
      >
        {paragraphs.length > 0 ? (
          <PageSection title={words.biography}>
            <div className="mt-2 flex flex-col gap-3 rounded-lg border border-border bg-card p-3.5 text-[15px] leading-[1.85] lg:p-6 lg:text-base lg:leading-[1.9]">
              {paragraphs.map((text, index) => (
                <p key={index} className="whitespace-pre-line break-words">
                  {text}
                </p>
              ))}
            </div>
          </PageSection>
        ) : null}
        <div className="flex flex-col gap-5">
          {channels.length > 0 ? (
            <PageSection title={strings.layout.footer.channels}>
              <ul className="mt-2.5 overflow-hidden rounded-lg border border-border bg-card" data-testid="channels">
                {channels.map(({ name, hint, href, icon: Icon }) => (
                  <li key={name} className="border-b border-table-line last:border-b-0">
                    <a
                      href={href}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="flex items-center gap-3 px-3.5 py-3 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                    >
                      <span className="flex size-10 shrink-0 items-center justify-center rounded-[10px] bg-badge-category text-badge-category-foreground">
                        <Icon className="size-5" strokeWidth={1.75} aria-hidden />
                      </span>
                      <span className="flex min-w-0 flex-1 flex-col">
                        <span className="text-[15px] font-semibold">{name}</span>
                        <span className="text-caption text-muted-foreground">{hint}</span>
                      </span>
                      <ExternalLink className="size-[18px] shrink-0 text-muted-foreground" strokeWidth={1.75} aria-hidden />
                    </a>
                  </li>
                ))}
              </ul>
            </PageSection>
          ) : null}
          {about.mosque ? <MosqueCard mosque={about.mosque} /> : null}
          {/* 006 opens this note with its page. */}
          {isOpen(askSection) ? (
            <p className="rounded-lg border border-sh-gold-300 bg-sh-gold-50 p-3.5 text-sm leading-[1.8] text-sh-ink-600 dark:border-border dark:bg-card dark:text-foreground">
              {words.ask.before}
              <Link href={askSection.href} className="font-semibold text-primary underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
                {strings.layout.askSheikh}
              </Link>
              {words.ask.after}
            </p>
          ) : null}
        </div>
      </PageMain>
    </>
  );
}
