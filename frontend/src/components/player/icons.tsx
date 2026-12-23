import { SKIP_SECONDS } from "@/lib/player/machine";

/** The filled play and pause signs, as the artboards draw them (Lesson, MiniPlayer, Series). */
export function PlayIcon({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false">
      <path d="M8 5v14l11-7z" />
    </svg>
  );
}

export function PauseIcon({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false">
      <rect x="6" y="4" width="4" height="16" rx="1" />
      <rect x="14" y="4" width="4" height="16" rx="1" />
    </svg>
  );
}

const TURN = {
  back: ["M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8", "M3 3v5h5"],
  forward: ["M21 12a9 9 0 1 1-9-9c2.5 0 4.9 1 6.7 2.7L21 8", "M21 3v5h-5"],
};

/** The turning arrow of «رجوع 15 ثانية» and «تقديم 15 ثانية» (Lesson artboard), with the number of seconds in it. */
export function SkipIcon({ way }: { way: keyof typeof TURN }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.75} strokeLinecap="round" aria-hidden="true" focusable="false">
      {TURN[way].map((path) => (
        <path key={path} d={path} />
      ))}
      <text x="12" y="15" textAnchor="middle" fontSize="8" fontWeight={600} fill="currentColor" stroke="none">
        {SKIP_SECONDS}
      </text>
    </svg>
  );
}
