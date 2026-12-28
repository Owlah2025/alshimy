const counted = new Set<string>();

/**
 * Tells the site that a lesson began to play, once for each lesson while the page is open (spec 006, FR-042).
 * No cookie goes with it, so nobody can say who it was (`BR-D3`); without an answer it is not counted, and that is all.
 */
export function countPlay(lessonID: string): void {
  if (counted.has(lessonID)) return;
  counted.add(lessonID);
  void fetch("/api/v1/plays", {
    method: "POST",
    credentials: "omit",
    keepalive: true,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ item_id: lessonID }),
  }).catch(() => undefined);
}
