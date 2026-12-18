/**
 * Work that leaving a part of the product would silently stop (D-119 items 12 and 13).
 *
 * A running upload lives in the page that started it: the instructor workspace's queue, or one
 * lesson's upload control in the course builder. A client navigation out of that part unmounts it
 * and its transfer stops. The browser asks before a tab closes (beforeunload); this asks before an
 * in-product navigation does the same thing — a link, a language switch, signing out.
 *
 * A guard names the path prefix it lives under. Leaving that prefix costs its work; moving within it
 * does not, so moving between builder steps or between workspace pages is never interrupted.
 */
export type LeaveGuard = {
  /** The path prefix the work survives under, such as "/en/instructor". */
  scope: () => string;
  /** The question to ask, in the reader's language. */
  message: () => string;
};

const guards = new Set<LeaveGuard>();

export function registerLeaveGuard(guard: LeaveGuard): () => void {
  guards.add(guard);
  return () => {
    guards.delete(guard);
  };
}

/** Whether `destination` is outside `scope`, comparing whole path segments. */
export function leavesScope(scope: string, destination: string): boolean {
  const base = scope.replace(/\/+$/, "");
  const path = destination.split(/[?#]/, 1)[0] ?? "";
  if (base === "") return false;
  return !(path === base || path.startsWith(`${base}/`));
}

/** The question for the first guard whose work `destination` would stop, or null to go freely. */
export function leaveMessage(destination: string): string | null {
  for (const guard of guards) {
    if (leavesScope(guard.scope(), destination)) return guard.message();
  }
  return null;
}

/** Asks before leaving when leaving would stop work; true means go ahead. */
export function confirmLeave(destination: string, ask: (message: string) => boolean = (message) => window.confirm(message)): boolean {
  const message = leaveMessage(destination);
  return message === null || ask(message);
}

/** For tests: how many guards are registered. */
export function activeLeaveGuards(): number {
  return guards.size;
}
