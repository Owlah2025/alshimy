import * as React from "react";
import { cn } from "@/lib/utils";

/**
 * The admin table of the AdminContent and AdminImport artboards: a white 12px-radius box that
 * scrolls sideways when it must, an ivory head, and a hairline between rows.
 */
export function AdminTable({
  caption,
  columns,
  children,
  minWidth = "min-w-[600px]",
  testID,
}: {
  caption: string;
  /** Each column's head and its width class. */
  columns: { label: string; className?: string }[];
  children: React.ReactNode;
  minWidth?: string;
  testID?: string;
}) {
  return (
    // Focusable, so a keyboard can scroll it at phone width.
    <div
      role="region"
      aria-label={caption}
      tabIndex={0}
      className="overflow-x-auto rounded-lg border border-border bg-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      data-testid={testID}
    >
      <table className={cn("w-full table-fixed border-separate border-spacing-0 text-small", minWidth)}>
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr>
            {columns.map((column) => (
              <th
                key={column.label}
                scope="col"
                className={cn(
                  "border-b border-table-line bg-background px-3.5 py-3 text-start text-[13px] font-semibold text-nav-muted",
                  column.className,
                )}
              >
                {column.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="[&>tr:last-child>*]:border-b-0">{children}</tbody>
      </table>
    </div>
  );
}

const cellClass = "border-b border-table-line px-3.5 py-3 text-start align-middle";

export function Cell({ className, ...props }: React.TdHTMLAttributes<HTMLTableCellElement>) {
  return <td className={cn(cellClass, "text-[13px] text-nav-muted", className)} {...props} />;
}

export function RowHead({ className, ...props }: React.ThHTMLAttributes<HTMLTableCellElement>) {
  return <th scope="row" className={cn(cellClass, "break-words font-medium text-foreground", className)} {...props} />;
}

/** A row title that acts: a full-row-height target, looking like text (AdminContent artboard). */
export const rowActionClass =
  "-my-2 inline-flex min-h-11 max-w-full items-center rounded-sm py-1 text-start font-[inherit] text-foreground hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";
