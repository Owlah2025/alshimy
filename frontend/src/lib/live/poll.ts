/** How long one question may wait for its answer. */
const LIMIT_MS = 10_000;

/**
 * Reads an address of the API from the browser: undefined when nobody answered. No cookie is sent, so the
 * answer cannot depend on who asks. `serverMS` is the server's clock, to the second.
 */
export async function readPublic<T>(path: string): Promise<{ body: T; serverMS: number } | undefined> {
  try {
    const response = await fetch(`/api/v1${path}`, { cache: "no-store", credentials: "omit", signal: AbortSignal.timeout(LIMIT_MS) });
    if (!response.ok) return undefined;
    return { body: (await response.json()) as T, serverMS: Date.parse(response.headers.get("date") ?? "") || Date.now() };
  } catch {
    return undefined;
  }
}

/**
 * Asks again and again while the page is visible, and at once when it becomes visible again (spec 004,
 * FR-026). A hidden page asks nothing. A question without an answer changes nothing, and neither does an
 * answer that a newer question has overtaken. `firstMS` is when the first question is due: the page itself has
 * an answer already.
 */
export function pollWhileVisible<T>(
  everyMS: number,
  firstMS: number,
  ask: () => Promise<T | undefined>,
  onAnswer: (answer: T) => void,
  page: Pick<Document, "visibilityState" | "addEventListener" | "removeEventListener"> = document,
): () => void {
  let turn = 0;
  const look = () => {
    clearTimeout(timer);
    if (page.visibilityState !== "visible") return;
    timer = setTimeout(look, everyMS);
    turn += 1;
    const mine = turn;
    void ask().then((answer) => {
      if (mine === turn && answer !== undefined) onAnswer(answer);
    });
  };
  let timer = setTimeout(look, firstMS);
  page.addEventListener("visibilitychange", look);
  return () => {
    turn += 1;
    clearTimeout(timer);
    page.removeEventListener("visibilitychange", look);
  };
}
