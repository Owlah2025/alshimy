import { formatDuration } from "@/lib/formatters/size";
import { strings } from "@/lib/strings";
import { PlayIcon } from "./icons";

/**
 * What stands in the place of a video before the press (Lesson and LessonDesktop artboards): the gold button, whose
 * player it is, and the length. Nothing is asked of anybody before.
 */
export function VideoPoster({ caption, duration, onStart }: { caption: string; duration: number | null; onStart: () => void }) {
  return (
    <>
      <button
        type="button"
        onClick={onStart}
        aria-label={strings.public.player.playVideo}
        className="absolute inset-0 flex size-full items-center justify-center rounded-[inherit] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-sh-gold-300"
      >
        <span className="flex size-16 items-center justify-center rounded-full bg-sh-gold-500 text-sh-navy-900 lg:size-[84px] lg:[&_svg]:size-[34px]">
          <PlayIcon size={26} />
        </span>
      </button>
      <span className="pointer-events-none absolute bottom-2.5 start-3 lg:bottom-3.5 lg:start-4">{caption}</span>
      {duration === null ? null : (
        <span className="pointer-events-none absolute bottom-2.5 end-3 lg:bottom-3.5 lg:end-4">{formatDuration(duration)}</span>
      )}
    </>
  );
}
