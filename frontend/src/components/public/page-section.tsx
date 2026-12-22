import Link from "next/link";
import { cn } from "@/lib/utils";

/** One part of the front page, with its title and the way to all of it (Main and HomeDesktop artboards). */
export function PageSection({
  title,
  more,
  large = false,
  className,
  children,
}: {
  title: string;
  more?: { href: string; label: string; className?: string };
  /** The first section's title is larger from 1024px. */
  large?: boolean;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <section className={className}>
      <div className="flex items-center justify-between gap-3">
        <h2 className={cn("text-h2 text-heading", large ? "lg:text-h1" : "lg:text-[28px]")}>{title}</h2>
        {more ? (
          <Link
            href={more.href}
            className={cn(
              "-my-2 flex min-h-11 shrink-0 items-center rounded-sm text-sm font-medium text-primary hover:text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:text-[15px]",
              more.className,
            )}
          >
            {more.label}
          </Link>
        ) : null}
      </div>
      {children}
    </section>
  );
}
