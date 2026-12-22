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
 */
export type NavIcon = LucideIcon | typeof MosqueIcon;
export type NavItem = { id: string; label: string; href: string; icon: NavIcon };

const items = strings.layout.items;

/** The menu drawer's eight sections (Menu artboard). */
export const menuItems: NavItem[] = [
  { id: "home", label: items.home, href: "/", icon: House },
  { id: "series", label: items.series, href: "/series", icon: BookOpen },
  { id: "lectures", label: items.lecturesLong, href: "/lectures", icon: Mic },
  { id: "qa", label: items.qa, href: "/qa", icon: MessageCircleQuestion },
  { id: "schedule", label: items.schedule, href: "/schedule", icon: CalendarDays },
  { id: "exams", label: items.exams, href: "/exams", icon: ClipboardCheck },
  // The prototype's own mosque: lucide-react 0.417 has none.
  { id: "about", label: items.about, href: "/about", icon: MosqueIcon },
  { id: "search", label: items.search, href: "/search", icon: Search },
];

/** The desktop header's six links (HomeDesktop artboard). */
export const desktopItems: Omit<NavItem, "icon">[] = [
  { id: "home", label: items.home, href: "/" },
  { id: "series", label: items.series, href: "/series" },
  { id: "lectures", label: items.lectures, href: "/lectures" },
  { id: "qa", label: items.qa, href: "/qa" },
  { id: "schedule", label: items.schedule, href: "/schedule" },
  { id: "about", label: items.about, href: "/about" },
];

/** The bottom navigation's four items (NavBar artboard). */
export const bottomItems: NavItem[] = [
  { id: "home", label: strings.nav.home, href: "/", icon: House },
  { id: "series", label: strings.nav.series, href: "/series", icon: BookOpen },
  { id: "ask", label: strings.nav.ask, href: "/ask", icon: MessageCircleQuestion },
  { id: "search", label: strings.nav.search, href: "/search", icon: Search },
];

/** The admin sidebar's ten items (AdminSidebar artboard). */
const adminLabels = strings.admin.items;
export const adminItems: NavItem[] = [
  { id: "dashboard", label: adminLabels.dashboard, href: "/admin", icon: House },
  { id: "series", label: adminLabels.series, href: "/admin/series", icon: BookOpen },
  { id: "import", label: adminLabels.import, href: "/admin/import", icon: Download },
  { id: "questions", label: adminLabels.questions, href: "/admin/questions", icon: MessageCircleQuestion },
  { id: "ijazah", label: adminLabels.ijazah, href: "/admin/ijazah", icon: Award },
  { id: "exams", label: adminLabels.exams, href: "/admin/exams", icon: ClipboardCheck },
  { id: "grading", label: adminLabels.grading, href: "/admin/grading", icon: PenLine },
  { id: "templates", label: adminLabels.templates, href: "/admin/templates", icon: FileText },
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
