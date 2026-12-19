import * as React from "react";
import { AlertCircle, CheckCircle2, Info } from "lucide-react";
import { cn } from "@/lib/utils";

const icons = {
  error: AlertCircle,
  success: CheckCircle2,
  info: Info,
};

export function Alert({
  tone = "info",
  title,
  children,
}: {
  tone?: keyof typeof icons;
  title: string;
  children?: React.ReactNode;
}) {
  const Icon = icons[tone];
  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      className={cn(
        "flex gap-3 rounded-lg border p-4 text-sm",
        tone === "error" && "border-destructive/25 bg-destructive/5",
        tone === "success" &&
          "border-sh-success/25 bg-sh-success-soft text-sh-navy-900 dark:bg-sh-success/15 dark:text-foreground",
        tone === "info" && "border-border bg-sh-navy-50 text-sh-navy-900 dark:bg-secondary dark:text-foreground",
      )}
    >
      <Icon className="mt-0.5 size-5 shrink-0" strokeWidth={1.75} aria-hidden />
      <div>
        <p className="font-semibold">{title}</p>
        {children ? <div className="mt-1 leading-6">{children}</div> : null}
      </div>
    </div>
  );
}
