import Link from "next/link";
import { ExternalLink } from "lucide-react";
import { FacebookFrame } from "@/components/player/facebook-frame";
import { PlayIcon } from "@/components/player/icons";
import { YouTubePlayer } from "@/components/player/youtube-frame";
import { Button } from "@/components/ui/button";
import type { LiveStream } from "@/lib/api/public-types";
import { startedAgo } from "@/lib/formatters/minutes-ago";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { HeroBand } from "./hero-band";

const words = strings.public.live;

/**
 * The live stream at the top of the front page (Main and HomeDesktop artboards with `liveNow`; D9, D10). On a
 * phone the panel stands between the badge and the title, on a desktop beside them. The panel is ours until the
 * press; after it nothing covers the player, so the number of viewers moves under the title. A stream that is
 * over while somebody watches loses its badge and its time, and nothing else.
 */
export function LiveHero({
  stream,
  over,
  started,
  sheikh,
  nowMS,
  onStart,
}: {
  stream: LiveStream;
  over: boolean;
  started: boolean;
  /** The sheikh's short name. */
  sheikh: string;
  nowMS: number;
  onStart: () => void;
}) {
  const platform = words.platforms[stream.platform];
  const badge = words.badge(sheikh);
  const card = stream.show_as === "card";
  const sentence = `${badge} ${platform.on}`.trim();
  // The sentence of a card (`BR-L4`) is said once: as the title when there is no other, else on the panel.
  const title = stream.title ?? (card ? sentence : badge);
  const viewers = stream.viewers ? words.viewers(stream.viewers) : null;
  const facts = [over ? null : startedAgo(stream.started_at, nowMS), !over && (started || card) ? viewers : null].filter((fact) => fact !== null);

  return (
    <HeroBand className="flex flex-col lg:grid">
      <div className="contents lg:block">
        {over ? null : (
          <p
            data-testid="live-badge"
            className="order-1 inline-flex items-center gap-2 self-start rounded-pill bg-sh-live px-3 py-1 text-caption font-semibold text-white lg:px-3.5 lg:py-[5px] lg:text-sm"
          >
            <span aria-hidden className="size-2 rounded-full bg-white" />
            {badge}
          </p>
        )}
        <h1
          className={cn(
            "order-3 break-words text-2xl leading-[1.4] text-white focus:outline-none lg:mt-[18px] lg:text-[44px] lg:leading-[1.35]",
            // A player has the link to its platform in between.
            card ? "mt-3.5" : "mt-1",
          )}
        >
          {title}
        </h1>
        {facts.length > 0 ? (
          <p data-testid="live-facts" className="order-4 mt-1 text-sm text-on-navy-muted lg:mt-2 lg:text-lg lg:leading-[1.7]">
            {facts.join(" · ")}
          </p>
        ) : null}
        <div className="order-5 mt-6 hidden gap-3 lg:flex">
          {card || started ? null : (
            <Button variant="gold" onClick={onStart} className="h-[50px] px-6 text-base focus-visible:ring-sh-gold-300 no-js:hidden">
              {words.watchHere}
            </Button>
          )}
          <Button
            asChild
            className="h-[50px] border border-sh-ivory/40 bg-transparent px-[22px] text-base font-medium text-sh-ivory hover:bg-white/10 focus-visible:ring-sh-gold-300"
          >
            <Link href="/schedule">{words.schedule}</Link>
          </Button>
        </div>
      </div>
      <div className={cn("order-2 lg:mt-0", over ? "" : "mt-3.5")}>
        <div
          data-testid="live-panel"
          className={cn(
            "relative aspect-video overflow-hidden rounded-lg border border-on-navy-border bg-sh-navy-950 lg:rounded-[16px]",
            !card && !started && "no-js:hidden",
          )}
        >
          {card ? (
            <div className="flex size-full flex-col items-center justify-center gap-4 p-4 text-center">
              <p className="text-caption text-sh-gold-300 lg:text-[15px]">{stream.title === null ? platform.caption : sentence}</p>
              <Button asChild variant="gold" className="text-[15px] focus-visible:ring-sh-gold-300">
                <a href={stream.url} target="_blank" rel="noopener">
                  {platform.watch}
                  <ExternalLink className="size-4" strokeWidth={1.75} aria-hidden />
                </a>
              </Button>
            </div>
          ) : started ? (
            <LivePlayer stream={stream} title={title} />
          ) : (
            <>
              <button
                type="button"
                onClick={onStart}
                aria-label={words.play}
                className="absolute inset-0 flex size-full flex-col items-center justify-center gap-2.5 rounded-[inherit] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-sh-gold-300 lg:gap-3"
              >
                <span className="flex size-[60px] items-center justify-center rounded-full bg-sh-gold-500 text-sh-navy-900 lg:size-[76px] lg:[&_svg]:size-[30px]">
                  <PlayIcon size={26} />
                </span>
                <span className="text-caption text-sh-gold-300 lg:text-[15px]">{platform.caption}</span>
              </button>
              {viewers === null ? null : (
                <span className="pointer-events-none absolute bottom-2.5 start-2.5 rounded-sm bg-sh-navy-950/80 px-2 py-0.5 text-xs text-sh-ivory lg:bottom-3.5 lg:start-3.5 lg:px-2.5 lg:py-[3px] lg:text-caption">
                  {viewers}
                </span>
              )}
            </>
          )}
        </div>
        {card ? null : (
          <a
            href={stream.url}
            target="_blank"
            rel="noopener"
            className="inline-flex h-11 items-center gap-1.5 rounded-md text-sm font-medium text-sh-gold-300 hover:text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300"
          >
            {platform.open}
            <ExternalLink className="size-4" strokeWidth={1.75} aria-hidden />
          </a>
        )}
      </div>
    </HeroBand>
  );
}

function LivePlayer({ stream, title }: { stream: LiveStream; title: string }) {
  if (stream.youtube_id !== null) return <YouTubePlayer id={stream.youtube_id} title={title} />;
  return stream.embed_url === null ? null : <FacebookFrame url={stream.embed_url} title={title} />;
}
