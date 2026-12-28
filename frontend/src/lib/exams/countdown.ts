/** `Date.now()` and `performance.now()` moved apart by more than this: a clock was set, or the device slept. */
const JUMP = 2000;

/**
 * The time of an attempt as the page shows it (contracts/attempts.md, "The page's clock"). It counts with a clock that nobody
 * can set, from what the server said was left. The device's own clock only tells when to ask again. The server decides anyway.
 */
export function createCountdown({ now = () => performance.now(), wallClock = () => Date.now() }: { now?: () => number; wallClock?: () => number } = {}) {
  let end: number | null = null;
  let apart = wallClock() - now();
  return {
    now,
    /**
     * So much was left at some moment between `asked` and now. What the page counts already stays when it can be true, so a slow
     * answer gives no time back.
     */
    told(remaining: number, asked: number): void {
      const latest = now() + remaining;
      end = end === null ? latest : Math.min(latest, Math.max(asked + remaining, end));
    },
    /** Milliseconds, or null before the server said anything. */
    left(): number | null {
      return end === null ? null : Math.max(0, end - now());
    },
    /** Whether a clock jumped since the last call. */
    jumped(): boolean {
      const before = apart;
      apart = wallClock() - now();
      return Math.abs(apart - before) > JUMP;
    },
  };
}

export type Countdown = ReturnType<typeof createCountdown>;

/** The minutes that are read aloud on the way from one time to another, or null. After a jump only the last one is still true. */
export function minuteToSay(before: number, after: number): number | null {
  if (after <= 0) return null;
  return [1, 5, 10].find((minutes) => before > minutes * 60_000 && after <= minutes * 60_000) ?? null;
}
