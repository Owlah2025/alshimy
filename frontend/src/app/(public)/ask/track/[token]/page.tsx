import type { Metadata } from "next";
import { BackTitleHeader } from "@/components/public/back-header";
import { PageMain } from "@/components/public/page-main";
import { TrackView } from "@/components/questions/track-view";
import { strings } from "@/lib/strings";

const words = strings.public.track;

/**
 * Nothing here says whose page it is or what stands in it: chat programs and search engines read this (FR-009). The
 * headers of these addresses, in `next.config.mjs` and at the edge, say the same.
 */
export const metadata: Metadata = {
  title: words.title,
  description: null,
  openGraph: null,
  twitter: null,
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

/**
 * `/ask/track/{token}` (Track artboard). The server sends this frame for every address and does not look at it; the
 * browser asks for the question (`contracts/ui-routes.md`; research R4).
 */
export default function TrackPage() {
  return (
    <>
      <BackTitleHeader href="/ask" label={words.back} title={words.title} />
      <PageMain className="flex flex-col gap-3 pt-4 lg:max-w-[768px]">
        <TrackView />
        <noscript>
          <p className="text-sm text-muted-foreground">{words.noScript}</p>
        </noscript>
      </PageMain>
    </>
  );
}
