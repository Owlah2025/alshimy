import type { PublishState } from "../api/content";

/** The states a record can move to from where it is; staying put is always one (data-model.md). */
const NEXT: Record<PublishState, PublishState[]> = {
  draft: ["draft", "published"],
  published: ["published", "hidden"],
  hidden: ["hidden", "published", "draft"],
};

export function canMove(from: PublishState, to: PublishState): boolean {
  return NEXT[from].includes(to);
}

type Versioned = { state: PublishState };

/**
 * Saves a record's fields and its publish state as the admin sees them: one save. On the way to
 * published the fields go first, so the server judges the new content; on the way out of published
 * the state goes first, so an edit that would not stand published is accepted. `onStep` gets each
 * saved version, so a refusal at the second step leaves the page holding the current one.
 */
export async function saveWithState<T extends Versioned>(
  record: T,
  target: PublishState,
  edit: ((record: T) => Promise<T>) | null,
  move: (record: T, state: PublishState) => Promise<T>,
  onStep: (record: T) => void,
): Promise<T> {
  let current = record;
  const step = async (action: Promise<T>) => {
    current = await action;
    onStep(current);
  };
  const moves = target !== record.state;
  if (moves && target !== "published") await step(move(current, target));
  if (edit) await step(edit(current));
  if (moves && target === "published") await step(move(current, target));
  return current;
}
