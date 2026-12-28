import * as React from "react";

const never = () => () => {};

/** False in the HTML the server sent, true once the page is alive. */
export function useHydrated(): boolean {
  return React.useSyncExternalStore(never, () => true, () => false);
}
