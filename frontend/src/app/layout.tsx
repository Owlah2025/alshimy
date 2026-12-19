import type { Metadata, Viewport } from "next";
import { Amiri, IBM_Plex_Sans_Arabic } from "next/font/google";
import { Providers } from "@/components/providers";
import { SkipLink } from "@/components/common/skip-link";
import { siteConfig } from "@/config/site";
import "./globals.css";

/**
 * The two families of `DESIGN_SYSTEM.md` §3 (research R9). `next/font` downloads them at build time
 * and serves them from the site, so visitors make no request to Google. Each exposes a CSS variable
 * that Tailwind's `font-display` and `font-body` read.
 */
const display = Amiri({
  subsets: ["arabic", "latin"],
  weight: ["400", "700"],
  variable: "--font-display",
  display: "swap",
});

const body = IBM_Plex_Sans_Arabic({
  subsets: ["arabic", "latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-body",
  display: "swap",
});

export const metadata: Metadata = {
  metadataBase: new URL(siteConfig.url),
  title: {
    default: siteConfig.name,
    template: `%s · ${siteConfig.name}`,
  },
  description: `${siteConfig.sheikhName} — ${siteConfig.mosqueLine}`,
  applicationName: siteConfig.name,
  authors: [{ name: siteConfig.sheikhName }],
  creator: siteConfig.name,
  alternates: { canonical: "/" },
  openGraph: {
    type: "website",
    locale: "ar_AR",
    url: siteConfig.url,
    siteName: siteConfig.name,
    title: siteConfig.name,
    description: `${siteConfig.sheikhName} — ${siteConfig.mosqueLine}`,
  },
  robots: { index: true, follow: true },
};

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
export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html
      lang="ar"
      dir="rtl"
      suppressHydrationWarning
      className={`${display.variable} ${body.variable}`}
    >
      <body>
        <Providers>
          <SkipLink />
          {children}
        </Providers>
      </body>
    </html>
  );
}
