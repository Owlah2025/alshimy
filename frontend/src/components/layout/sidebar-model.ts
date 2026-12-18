import type { WorkspaceNavigationItem, WorkspaceNavigationKey } from "./role-workspace-navigation";

/**
 * The unified sidebar's pure decisions (D-119 item 13): which entry is the current page, how the
 * Admin workspace's entries are grouped, and how the pin preference is stored. Kept apart from the
 * component so they are tested without a renderer.
 */

/**
 * The href of the entry that names the page being read, or `null` when none does.
 *
 * The longest entry that is the path itself or a parent segment of it wins, so `/en/admin/users/42`
 * marks Users rather than the Admin home it also sits under. An entry is a parent only on a segment
 * boundary: `/en/admin/course-access` is not under `/en/admin/courses`. The site root `/` is never
 * a parent, or Home would be current on every page.
 */
export function currentEntryHref(pathname: string, hrefs: readonly string[]): string | null {
  const path = stripTrailingSlash(pathname);
  let best: string | null = null;
  for (const href of hrefs) {
    const candidate = stripTrailingSlash(href);
    const matches = path === candidate || (candidate !== "/" && path.startsWith(`${candidate}/`));
    if (matches && (best === null || candidate.length > stripTrailingSlash(best).length)) best = href;
  }
  return best;
}

function stripTrailingSlash(value: string): string {
  const path = value.split(/[?#]/)[0] ?? value;
  return path.length > 1 && path.endsWith("/") ? path.slice(0, -1) : path;
}

export type WorkspaceNavigationGroupKey = "operate" | "catalogue" | "operations";

const ADMIN_GROUP: Record<WorkspaceNavigationKey, WorkspaceNavigationGroupKey> = {
  // The V3 prototype's Admin sidebar, under its own heading (D-119 item 13). The Activity Center is
  // where after-the-fact oversight of what Instructors did starts (item 8).
  adminHome: "operate",
  adminAudit: "operate",
  courseAccess: "operate",
  adminCourses: "operate",
  adminUsers: "operate",
  academicCatalog: "operate",
  // Existing pages the prototype did not redesign, re-housed under the new shell.
  courseReview: "catalogue",
  subjectDemand: "catalogue",
  bundles: "catalogue",
  adminInstructorProfiles: "catalogue",
  courseLifecycle: "catalogue",
  adminAnalytics: "operations",
  reportedContent: "operations",
  adminEmailDeliveries: "operations",
  adminMediaFailures: "operations",
  staffOperations: "operations",
  // Instructor keys never reach the Admin grouping; they are listed so the record stays total.
  instructorStudio: "operate",
  instructorProfile: "operate",
  instructorDashboard: "operate",
  courseBuilder: "operate",
};

const GROUP_ORDER: readonly WorkspaceNavigationGroupKey[] = ["operate", "catalogue", "operations"];

/**
 * The Admin workspace's entries in labelled groups, each group keeping the order the navigation
 * itself gives. Sixteen entries in one undivided column is a list to read, not a sidebar to scan.
 * Empty groups are dropped, so a group heading never stands over nothing.
 */
export function groupAdminNavigation(
  items: readonly WorkspaceNavigationItem[],
): Array<{ group: WorkspaceNavigationGroupKey; items: WorkspaceNavigationItem[] }> {
  return GROUP_ORDER.map((group) => ({ group, items: items.filter((item) => ADMIN_GROUP[item.key] === group) })).filter(
    (entry) => entry.items.length > 0,
  );
}

/** Where the pin preference lives. One preference for every role: it is about the reader's screen. */
export const SIDEBAR_PIN_STORAGE_KEY = "gradex.sidebar.pinned";

/** The attribute on <html> that carries the pin, set before the first paint and on every toggle. */
export const SIDEBAR_PIN_ATTRIBUTE = "data-sidebar-pinned";

/**
 * Runs in the document head before the page paints, so a pinned sidebar is drawn pinned on the first
 * frame instead of arriving as a 68px rail that jumps to 248px once React has mounted. It only reads
 * the stored preference and sets one attribute; a storage that refuses access costs the preference.
 */
export const SIDEBAR_PIN_BOOTSTRAP = `try{if(window.localStorage.getItem(${JSON.stringify(SIDEBAR_PIN_STORAGE_KEY)})==="1")document.documentElement.setAttribute(${JSON.stringify(SIDEBAR_PIN_ATTRIBUTE)},"true")}catch(e){}`;

export function readPinned(storage: Pick<Storage, "getItem"> | null | undefined): boolean {
  try {
    return storage?.getItem(SIDEBAR_PIN_STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

export function writePinned(storage: Pick<Storage, "setItem" | "removeItem"> | null | undefined, pinned: boolean): void {
  try {
    if (pinned) storage?.setItem(SIDEBAR_PIN_STORAGE_KEY, "1");
    else storage?.removeItem(SIDEBAR_PIN_STORAGE_KEY);
  } catch {
    // A storage that refuses writes (private mode, quota) costs only the preference.
  }
}
