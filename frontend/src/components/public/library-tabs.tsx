import Link from "next/link";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const tabs = [
  { id: "series", label: strings.layout.items.series, href: "/series" },
  { id: "lectures", label: strings.public.library.lectures, href: "/lectures" },
] as const;

/**
 * السلاسل العلمية · محاضرات متفرقة (Series artboard). Each is a page with an address of its own, so they
 * are links and not a tab set; the drawing is the one of `ui/tabs.tsx`.
 */
export function LibraryTabs({ active }: { active: (typeof tabs)[number]["id"] }) {
  return (
    <nav aria-label={strings.public.library.kind} className="grid grid-cols-2 px-4 lg:mt-3 lg:flex lg:border-b lg:border-border lg:px-0">
      {tabs.map((tab) => (
        <Link
          key={tab.id}
          href={tab.href}
          aria-current={tab.id === active ? "page" : undefined}
          className={cn(
            "flex min-h-11 items-center justify-center border-b-[3px] text-center text-[15px] font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring lg:-mb-px lg:px-6",
            tab.id === active ? "border-sh-gold-500 text-heading" : "border-transparent text-muted-foreground hover:text-foreground",
          )}
        >
          {tab.label}
        </Link>
      ))}
    </nav>
  );
}
