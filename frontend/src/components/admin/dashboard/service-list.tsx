import * as React from "react";
import Link from "next/link";
import { Badge, type BadgeProps } from "@/components/ui/badge";
import { serviceLines } from "@/lib/admin/board";
import type { Services, ServiceState } from "@/lib/api/dashboard";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { headingClass } from "./heading";

const words = strings.board;

const badges: Record<ServiceState, BadgeProps["variant"]> = { ok: "completed", warn: "pending", bad: "failed", off: "quiet" };
const bars: Record<ServiceState, string> = { ok: "bg-switch-on", warn: "bg-sh-gold-500", bad: "bg-destructive", off: "bg-muted-foreground" };

/** «حالة الخدمات». The bar repeats what the sentence says, so nobody has to see it. `children`: the line at the end. */
export function ServiceList({ services, now, children }: { services: Services; now: Date; children: React.ReactNode }) {
  return (
    <section aria-labelledby="board-services" className="min-w-0 flex-[1_1_300px] rounded-lg border border-border bg-card">
      <h2 id="board-services" className={cn(headingClass, "border-b border-table-line px-4 py-3.5")}>
        {words.services}
      </h2>
      <ul data-testid="board-services" className="divide-y divide-table-line border-b border-table-line">
        {serviceLines(services, now).map(({ id, state, badge, detail, link, share }) => (
          <li key={id} data-testid={`service-${id}`} data-state={state} className="px-4 py-3">
            <div className="flex items-center justify-between gap-2">
              <h3 className="font-body text-small font-semibold text-foreground">{words.names[id]}</h3>
              <Badge size="sm" variant={badges[state]}>
                {badge}
              </Badge>
            </div>
            <p className="mt-1 text-[13px] leading-[1.6] text-nav-muted">
              {link ? (
                <Link href={link.href} className="font-semibold text-destructive underline underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
                  {link.label}
                </Link>
              ) : null}
              {link && detail ? " · " : null}
              {detail}
            </p>
            {share === undefined ? null : (
              <div aria-hidden className="mt-2 h-1.5 overflow-hidden rounded-pill bg-border">
                <div className={cn("h-full rounded-pill", bars[state])} style={{ inlineSize: `${share * 100}%` }} />
              </div>
            )}
          </li>
        ))}
      </ul>
      <p className="px-4 py-3 text-xs leading-[1.6] text-muted-foreground">{children}</p>
    </section>
  );
}
