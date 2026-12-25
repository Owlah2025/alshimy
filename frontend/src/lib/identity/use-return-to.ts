"use client";

import * as React from "react";
import { safeReturnTo } from "./return-to";

const never = () => () => {};
const search = () => window.location.search;
const nothing = () => "";

/**
 * The part of the address after the «?», empty in the page the server sends. `useSearchParams` would leave the whole form
 * out of that page.
 */
export function usePageSearch(): URLSearchParams {
  const text = React.useSyncExternalStore(never, search, nothing);
  return React.useMemo(() => new URLSearchParams(text), [text]);
}

/** Where the visitor came from, when that is a page of this site (FR-008). It is checked here, at every page anew. */
export function useReturnTo(): string | null {
  return safeReturnTo(usePageSearch().get("returnTo"));
}
