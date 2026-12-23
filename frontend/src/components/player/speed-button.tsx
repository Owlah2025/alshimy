import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * The speed pill of the audio player (Lesson and LessonDesktop artboards): 32px high in a 44px target.
 * Its name says the speed, which the artboard's «سرعة التشغيل» leaves out.
 */
export function SpeedButton({ speed, onPress, className }: { speed: number; onPress: () => void; className?: string }) {
  const label = `${strings.public.player.speed} ${speed}×`;
  return (
    <button
      type="button"
      onClick={onPress}
      aria-label={label}
      className={cn(
        "relative inline-flex h-8 items-center rounded-pill border border-sh-gold-500 px-3.5 text-caption font-semibold text-sh-gold-300 after:absolute after:-inset-y-1.5 after:inset-x-0 after:content-[''] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300 lg:h-[34px] lg:text-sm",
        className,
      )}
    >
      <span className="lg:hidden">{label}</span>
      <span className="hidden lg:inline">{speed}×</span>
    </button>
  );
}
