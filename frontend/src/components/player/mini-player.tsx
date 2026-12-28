"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Headphones, X } from "lucide-react";
import { useBars } from "@/components/layout/bars";
import { PlayerSlot } from "@/components/layout/player-slot";
import { formatDuration } from "@/lib/formatters/size";
import { isRunning, nextSpeed } from "@/lib/player/machine";
import { samePage } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { PauseIcon, PlayIcon, SkipIcon } from "./icons";
import { usePlayer, type LessonTrack } from "./player-provider";
import { SeekBar } from "./seek-bar";
import { SpeedButton } from "./speed-button";

const words = strings.public.player;

const roundButton =
  "flex size-11 shrink-0 items-center justify-center rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";
const playButton = cn(roundButton, "bg-sh-gold-500 text-sh-navy-900 lg:size-[46px]");
const quietButton = cn(roundButton, "[&_svg]:size-6");
const twoLines = "flex min-w-0 flex-col rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300";

/**
 * What the small player shows here: the lesson it holds, or after its end the one that comes next. Nothing
 * on that lesson's own page, where the large player is (Q15), nothing after the last lesson, and nothing beside an exam: the
 * lesson goes on, it is an exam at home.
 */
function useShown(): { lesson: LessonTrack; ended: boolean } | null {
  const { state, next } = usePlayer();
  const pathname = usePathname() ?? "/";
  const bars = useBars();
  const ended = state.status === "ended";
  const lesson = ended ? next : state.track;
  if (!lesson || !state.track || !bars || samePage(pathname, state.track.href) || samePage(pathname, lesson.href)) return null;
  return { lesson, ended };
}

/**
 * The small player (MiniPlayer artboard; from 1024px the bottom bar of HomeDesktop, with the bar and the
 * speed). It holds the lesson while the visitor goes on through the site (FR-019).
 */
export function MiniPlayer() {
  const player = usePlayer();
  const shown = useShown();
  if (!shown) return null;
  return (
    <PlayerSlot label={words.name}>
      {shown.ended ? <NextLesson lesson={shown.lesson} onPlay={player.startNext} onClose={player.close} /> : <HeldLesson lesson={shown.lesson} />}
    </PlayerSlot>
  );
}

/** The room that the small player needs at the end of the page: as high as the player at any size of text. */
export function MiniPlayerSpace() {
  if (!useShown()) return null;
  return (
    <div aria-hidden className="invisible flex min-h-16 flex-col justify-center lg:min-h-[71px]">
      <span className="text-sm">&nbsp;</span>
      <span className="text-xs">&nbsp;</span>
    </div>
  );
}

function HeldLesson({ lesson }: { lesson: LessonTrack }) {
  const { state, toggle, skip, seek, setSpeed, close } = usePlayer();
  const { position, duration, speed } = state;
  const running = isRunning(state);
  const failed = state.status === "error";
  const at = formatDuration(position);
  const total = duration === null ? null : formatDuration(duration);
  return (
    <>
      <span aria-hidden className="absolute inset-x-0 top-0 h-[3px] bg-on-navy-border lg:hidden">
        <span className="block h-full bg-sh-gold-500" style={{ width: `${duration ? (position / duration) * 100 : 0}%` }} />
      </span>
      <Link href={lesson.href} prefetch={false} className={cn(twoLines, "flex-1 lg:hidden")}>
        <span className="truncate text-sm font-semibold">{lesson.title}</span>
        {failed ? (
          <span className="text-xs text-on-navy-muted">{words.error}</span>
        ) : (
          <span className="flex text-xs text-on-navy-muted">
            <span className="truncate">{lesson.subtitle}</span>
            <span className="shrink-0 whitespace-pre"> · {total === null ? at : words.positionText(at, total)}</span>
          </span>
        )}
      </Link>
      <div className="flex shrink-0 items-center lg:gap-1">
        <button type="button" aria-label={words.back} onClick={() => skip(-1)} className={quietButton}>
          <SkipIcon way="back" />
        </button>
        <button
          type="button"
          aria-label={running ? words.pause : failed ? words.retry : words.play}
          aria-busy={state.status === "loading"}
          onClick={toggle}
          className={playButton}
        >
          {running ? <PauseIcon size={18} /> : <PlayIcon size={18} />}
        </button>
        <button type="button" aria-label={words.forward} onClick={() => skip(1)} className={quietButton}>
          <SkipIcon way="forward" />
        </button>
      </div>
      <Link href={lesson.href} prefetch={false} className={cn(twoLines, "hidden max-w-[360px] lg:flex")}>
        <span className="truncate text-[15px] font-semibold">{lesson.title}</span>
        <span className="truncate text-caption text-on-navy-muted">{failed ? words.error : lesson.subtitle}</span>
      </Link>
      <div className="hidden min-w-[120px] flex-1 items-center gap-2.5 text-xs text-on-navy-muted lg:flex">
        <span>{at}</span>
        <SeekBar position={position} duration={duration} onSeek={seek} className="min-w-0 flex-1" />
        <span>{total}</span>
      </div>
      <SpeedButton speed={speed} onPress={() => setSpeed(nextSpeed(speed))} className="hidden lg:inline-flex" />
      <CloseButton onPress={close} className="hidden lg:flex" />
    </>
  );
}

function NextLesson({ lesson, onPlay, onClose }: { lesson: LessonTrack; onPlay: () => void; onClose: () => void }) {
  return (
    <>
      <Tile />
      <Link href={lesson.href} prefetch={false} className={cn(twoLines, "flex-1")}>
        <span className="truncate text-xs text-on-navy-muted lg:text-caption">{words.next}</span>
        <span className="truncate text-sm font-semibold lg:text-[15px]">{lesson.title}</span>
      </Link>
      <button type="button" aria-label={words.playNext} onClick={onPlay} className={playButton}>
        <PlayIcon size={18} />
      </button>
      <CloseButton onPress={onClose} />
    </>
  );
}

/** The drawn square with the headphones. */
function Tile() {
  return (
    <span aria-hidden className="flex size-10 shrink-0 items-center justify-center rounded-md border border-sh-gold-500 bg-sh-navy-700 text-sh-gold-300">
      <Headphones className="size-[18px]" strokeWidth={1.75} />
    </span>
  );
}

function CloseButton({ onPress, className }: { onPress: () => void; className?: string }) {
  return (
    <button type="button" aria-label={words.close} onClick={onPress} className={cn(quietButton, "text-on-navy-muted [&_svg]:size-5", className)}>
      <X strokeWidth={1.75} aria-hidden />
    </button>
  );
}
