import {
  Award,
  BookOpen,
  CalendarDays,
  ClipboardCheck,
  Download,
  FileText,
  House,
  MessageCircleQuestion,
  Mic,
  PenLine,
  Radio,
  Search,
  SlidersHorizontal,
  type LucideIcon,
} from "lucide-react";
import { strings } from "../../lib/strings";
import { MosqueIcon } from "../brand/mosque-icon";

/**
 * Every navigation list of the site, in the prototype's order, with its route and icon. The menu,
 * the desktop header, the bottom navigation and the admin sidebar read these lists, so a route is
 * named in one place (`contracts/ui-routes.md`).
 *
 * `opensIn` names the feature that builds a section that has no page yet. Such a section has no link
 * anywhere and its address is "not found" (spec 009, FR-008). To open one, add its page and take its
 * `opensIn` away; `navigation.test.ts` fails when only one of the two is done (README.md here).
 */
export type NavIcon = LucideIcon | typeof MosqueIcon;
export type Section = { href: string; opensIn?: string };
export type NavItem = Section & { id: string; label: string; icon: NavIcon };

/** Whether the section has its page. */
export function isOpen(section: Section): boolean {
  return section.opensIn === undefined;
}

/** The entries of a list that a visitor or an admin gets to see. */
export function openItems<T extends Section>(list: readonly T[]): T[] {
  return list.filter(isOpen);
}

const items = strings.layout.items;

/** The menu drawer's sections (Menu artboard). */
export const menuItems: NavItem[] = [
  { id: "home", label: items.home, href: "/", icon: House },
  { id: "series", label: items.series, href: "/series", icon: BookOpen },
  { id: "lectures", label: items.lecturesLong, href: "/lectures", icon: Mic },
  { id: "qa", label: items.qa, href: "/qa", icon: MessageCircleQuestion, opensIn: "006" },
  { id: "schedule", label: items.schedule, href: "/schedule", icon: CalendarDays },
  { id: "exams", label: items.exams, href: "/exams", icon: ClipboardCheck, opensIn: "007" },
  // The prototype's own mosque: lucide-react 0.417 has none.
  { id: "about", label: items.about, href: "/about", icon: MosqueIcon },
  { id: "search", label: items.search, href: "/search", icon: Search },
];

/** The desktop header's links (HomeDesktop artboard). */
export const desktopItems: Omit<NavItem, "icon">[] = [
  { id: "home", label: items.home, href: "/" },
  { id: "series", label: items.series, href: "/series" },
  { id: "lectures", label: items.lectures, href: "/lectures" },
  { id: "qa", label: items.qa, href: "/qa", opensIn: "006" },
  { id: "schedule", label: items.schedule, href: "/schedule" },
  { id: "about", label: items.about, href: "/about" },
];

/** The bottom navigation's items (NavBar artboard). */
export const bottomItems: NavItem[] = [
  { id: "home", label: strings.nav.home, href: "/", icon: House },
  { id: "series", label: strings.nav.series, href: "/series", icon: BookOpen },
  { id: "ask", label: strings.nav.ask, href: "/ask", icon: MessageCircleQuestion },
  { id: "search", label: strings.nav.search, href: "/search", icon: Search },
];

/** Site links of the desktop footer (HomeDesktop artboard). */
export const footerItems: Omit<NavItem, "icon">[] = [
  { id: "series", label: items.series, href: "/series" },
  { id: "qa", label: items.qa, href: "/qa", opensIn: "006" },
  { id: "schedule", label: items.schedule, href: "/schedule" },
  { id: "privacy", label: strings.layout.footer.privacy, href: "/privacy" },
];

/** The two buttons of the menu and the desktop header; `/about` names the second one too. */
export const accountSection: Section = { href: "/me", opensIn: "007" };
export const askSection: Section = { href: "/ask" };
/** The published answers, where «اسأل الشيخ» leads to them. */
export const answersSection: Section = { href: "/qa", opensIn: "006" };

/** The tabs of الإعدادات (AdminSettings artboard). */
export const settingsTabs = [
  { id: "general", href: "/admin/settings" },
  { id: "admins", href: "/admin/settings?tab=admins" },
  { id: "channels", href: "/admin/settings?tab=channels" },
  { id: "questions", href: "/admin/settings?tab=questions", opensIn: "006" },
  { id: "schedule", href: "/admin/settings?tab=schedule" },
] as const satisfies readonly (Section & { id: string })[];
export type SettingsTab = Exclude<(typeof settingsTabs)[number], { opensIn: string }>["id"];

/** The admin sidebar's items (AdminSidebar artboard). Until the dashboard is built, `/admin` leads to السلاسل والدروس. */
const adminLabels = strings.admin.items;
export const adminItems: NavItem[] = [
  { id: "dashboard", label: adminLabels.dashboard, href: "/admin", icon: House, opensIn: "006" },
  { id: "series", label: adminLabels.series, href: "/admin/series", icon: BookOpen },
  { id: "import", label: adminLabels.import, href: "/admin/import", icon: Download },
  { id: "questions", label: adminLabels.questions, href: "/admin/questions", icon: MessageCircleQuestion, opensIn: "006" },
  { id: "ijazah", label: adminLabels.ijazah, href: "/admin/ijazah", icon: Award, opensIn: "008" },
  { id: "exams", label: adminLabels.exams, href: "/admin/exams", icon: ClipboardCheck, opensIn: "007" },
  { id: "grading", label: adminLabels.grading, href: "/admin/grading", icon: PenLine, opensIn: "007" },
  { id: "templates", label: adminLabels.templates, href: "/admin/templates", icon: FileText, opensIn: "008" },
  { id: "live", label: adminLabels.live, href: "/admin/live", icon: Radio },
  { id: "settings", label: adminLabels.settings, href: "/admin/settings", icon: SlidersHorizontal },
];

function within(pathname: string, root: string): boolean {
  return pathname === root || pathname.startsWith(`${root}/`);
}

/** The bottom-navigation item a path lights, or null (`contracts/ui-routes.md`). */
export function activeBottomItem(pathname: string): string | null {
  if (pathname === "/") return "home";
  if (["/series", "/lectures", "/category"].some((root) => within(pathname, root))) return "series";
  if (within(pathname, "/ask") || within(pathname, "/qa")) return "ask";
  if (within(pathname, "/search")) return "search";
  return null;
}

/** The desktop-header link a path underlines, or null. */
export function activeDesktopItem(pathname: string): string | null {
  if (pathname === "/") return "home";
  const match = desktopItems.find((item) => item.href !== "/" && within(pathname, item.href));
  return match ? match.id : null;
}

/** The admin sidebar item a path lights: the longest matching route, `/admin` itself last. */
export function activeAdminItem(pathname: string): string | null {
  // Standalone items are a tab of السلاسل والدروس (spec 002), so their editor lights it.
  if (within(pathname, "/admin/items")) return "series";
  const match = adminItems
    .filter((item) => item.href !== "/admin" && within(pathname, item.href))
    .sort((a, b) => b.href.length - a.href.length)[0];
  if (match) return match.id;
  return pathname === "/admin" || pathname === "/admin/" ? "dashboard" : null;
}
