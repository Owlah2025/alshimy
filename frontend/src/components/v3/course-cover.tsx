import { cn } from "@/lib/utils";

/**
 * The V3 prototype's generated course cover (D-119 item 13): a brand gradient, the bird mark's
 * shape in the top inline-end corner, the Subject code in mono and the title — never a photo.
 *
 * The prototype let an Instructor pick one of four styles; the product stores no such choice, so the
 * style is derived from the Course id and stays stable for a Course across every surface that draws
 * it (My courses, the store, My learning).
 */
export type CoverStyle = "blue" | "navy" | "orange" | "slate";

const STYLES: readonly CoverStyle[] = ["blue", "navy", "orange", "slate"];

export function coverStyleFor(seed: string): CoverStyle {
  let hash = 0;
  for (let index = 0; index < seed.length; index++) hash = (hash * 31 + seed.charCodeAt(index)) | 0;
  return STYLES[Math.abs(hash) % STYLES.length]!;
}

const BACKGROUND: Record<CoverStyle, string> = {
  blue: "bg-[linear-gradient(140deg,#1e4ed8,#4f7cff)]",
  navy: "bg-[linear-gradient(140deg,#0d1b2a,#1e2a3a_60%,#1e4ed8)]",
  orange: "bg-[linear-gradient(140deg,#0d1b2a,#364453)]",
  slate: "bg-[linear-gradient(140deg,#364453,#64748b)]",
};

export function CourseCover({
  courseID,
  title,
  code,
  size = "card",
  className,
}: {
  /** The Course's id: never shown, only the seed of its cover style. */
  courseID: string;
  title: string;
  code?: string | null;
  size?: "card" | "big";
  className?: string;
}) {
  const style = coverStyleFor(courseID);
  return (
    <div
      aria-hidden="true"
      data-cover-style={style}
      className={cn(
        "relative flex flex-col justify-end overflow-hidden rounded-md p-3.5 text-white",
        size === "big" ? "h-[clamp(150px,22vw,240px)]" : "aspect-video",
        BACKGROUND[style],
        className,
      )}
    >
      {style === "orange" ? <span className="absolute inset-y-0 start-0 w-1.5 bg-gx-orange" /> : null}
      <svg
        viewBox="0 0 100 100"
        className="absolute -end-3 -top-3 h-auto w-[46%] opacity-90"
      >
        <path d="M50 22 L72 58 L50 51 L28 58 Z" fill="rgba(255,255,255,.22)" />
        <path d="M50 51 L72 58 L57 76 Z" fill="rgba(255,255,255,.14)" />
        <path d="M72 58 L84 55 L77 64 Z" fill="#ff7e4d" />
      </svg>
      {code ? (
        <span dir="ltr" className="relative font-mono text-[0.78rem] opacity-90 [unicode-bidi:isolate]">
          {code}
        </span>
      ) : null}
      <span
        className={cn(
          "relative text-balance font-display font-bold leading-tight",
          size === "big" ? "text-[1.35rem]" : "text-[1.05rem]",
        )}
      >
        <bdi>{title}</bdi>
      </span>
    </div>
  );
}
