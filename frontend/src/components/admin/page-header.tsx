import * as React from "react";

/** The head of an admin page (AdminContent, AdminImport artboards): title, line under it, actions. */
export function PageHeader({
  crumb,
  title,
  subtitle,
  children,
  actions,
}: {
  crumb?: React.ReactNode;
  title: string;
  subtitle?: string;
  /** Under the title: the badges. */
  children?: React.ReactNode;
  actions?: React.ReactNode;
}) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0">
        {crumb ? <p className="text-caption text-muted-foreground">{crumb}</p> : null}
        <h1 className="mt-0.5 break-words text-h1 text-heading">{title}</h1>
        {subtitle ? <p className="mt-0.5 text-small text-muted-foreground">{subtitle}</p> : null}
        {children ? <div className="mt-1.5 flex flex-wrap gap-2">{children}</div> : null}
      </div>
      {actions ? <div className="flex flex-wrap gap-2">{actions}</div> : null}
    </header>
  );
}
