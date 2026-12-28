import { ProblemError } from "../api/problem";

/** Seconds before a question is asked again; the last one stays. */
const PAUSES = [1, 2, 4, 8];

/**
 * Asks until the server answers, as the question who is signed in does (research R6): the page of an attempt opens by itself
 * when the connection is there again. A refusal is an answer; no connection, a fault and too many requests are none.
 */
export async function askUntilAnswered<T>(
  ask: () => Promise<T>,
  signal: AbortSignal,
  wait: (seconds: number) => Promise<void> = (seconds) => new Promise((go) => setTimeout(go, seconds * 1000)),
): Promise<T> {
  for (let round = 0; ; round += 1) {
    signal.throwIfAborted();
    try {
      return await ask();
    } catch (error) {
      const status = error instanceof ProblemError ? error.problem.status : 0;
      if (status >= 400 && status < 500 && status !== 429) throw error;
      signal.throwIfAborted();
      const pause = PAUSES[Math.min(round, PAUSES.length - 1)];
      await wait(status === 429 ? Math.max(pause, (error as ProblemError).retryAfter ?? 0) : pause);
    }
  }
}
