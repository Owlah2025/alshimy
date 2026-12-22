import type { Metadata, Viewport } from "next";
import { Amiri, IBM_Plex_Sans_Arabic } from "next/font/google";
import { Providers } from "@/components/providers";
import { SkipLink } from "@/components/common/skip-link";
import { SiteProvider } from "@/components/site-provider";
import { siteConfig } from "@/config/site";
import { getSite } from "@/lib/site-settings";
import "./globals.css";

/**
 * The two families of `DESIGN_SYSTEM.md` §3 (research R9). `next/font` downloads them at build time
 * and serves them from the site, so visitors make no request to Google. Each exposes a CSS variable
 * that Tailwind's `font-display` and `font-body` read.
 *
 * Only what the site uses is loaded (Ahmed, 2026-12-19): Amiri 700 for headings and names, IBM Plex
 * Sans Arabic 400/500/600 for everything else, Arabic subset only (Latin letters and digits fall
 * back to the system font). Both families draw text above the fold on every page — the header name
 * is Amiri, the navigation is IBM Plex — so both are preloaded; that is four font files.
 */
const display = Amiri({
  subsets: ["arabic"],
  weight: ["700"],
  variable: "--font-display",
  display: "swap",
  preload: true,
});

const body = IBM_Plex_Sans_Arabic({
  subsets: ["arabic"],
  weight: ["400", "500", "600"],
  variable: "--font-body",
  display: "swap",
  preload: true,
});

/** How long a prerendered page may keep the settings it was made with (research R9). */
export const revalidate = 60;

export async function generateMetadata(): Promise<Metadata> {
  const site = await getSite();
  return {
    metadataBase: new URL(siteConfig.url),
    title: {
      default: site.name,
      template: `%s · ${site.name}`,
    },
    description: `${site.sheikhName} — ${site.mosqueLine}`,
    applicationName: site.name,
    authors: [{ name: site.sheikhName }],
    creator: site.name,
    alternates: { canonical: "/" },
    openGraph: {
      type: "website",
      locale: "ar_AR",
      url: siteConfig.url,
      siteName: site.name,
      title: site.name,
      description: `${site.sheikhName} — ${site.mosqueLine}`,
    },
    robots: { index: true, follow: true },
  };
}

/** The browser chrome colour: the `--background` token of each theme (`DESIGN_SYSTEM.md` §2.2). */
export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#F6F4EF" },
    { media: "(prefers-color-scheme: dark)", color: "#0E1726" },
  ],
};

/**
 * The root document. The site is Arabic only (`BR-G1`): every page is `lang="ar"` and
 * `dir="rtl"`, there is no locale segment and no language switch.
 */
export default async function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html
      lang="ar"
      dir="rtl"
      suppressHydrationWarning
      className={`${display.variable} ${body.variable}`}
    >
      <body>
        <Providers>
          <SiteProvider site={await getSite()}>
            <SkipLink />
            {children}
          </SiteProvider>
        </Providers>
      </body>
    </html>
  );
}
