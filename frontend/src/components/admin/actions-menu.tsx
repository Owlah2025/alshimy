"use client";

import * as React from "react";
import { MoreHorizontal } from "lucide-react";
import { stepOf } from "@/components/player/quality-menu";
import { cn } from "@/lib/utils";
import { iconButtonClass } from "./panel";

export type MenuAction = { label: string; destructive?: boolean; onChoose: () => void };

/**
 * What is seldom done with a record, behind one button. The arrows move, Escape and a press elsewhere close, and the
 * focus goes back to the button before the action runs, so a window that it opens gives the focus back there.
 */
export function ActionsMenu({ label, actions }: { label: string; actions: MenuAction[] }) {
  const [open, setOpen] = React.useState(false);
  const button = React.useRef<HTMLButtonElement>(null);
  const list = React.useRef<HTMLDivElement>(null);
  const id = React.useId();

  React.useEffect(() => {
    if (!open) return;
    list.current?.querySelector<HTMLElement>("[role=menuitem]")?.focus();
    const elsewhere = (event: PointerEvent) => {
      const at = event.target as Node;
      if (!list.current?.contains(at) && !button.current?.contains(at)) setOpen(false);
    };
    document.addEventListener("pointerdown", elsewhere);
    return () => document.removeEventListener("pointerdown", elsewhere);
  }, [open]);

  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  return (
    <div className="relative">
      <button
        ref={button}
        type="button"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen(!open)}
        className={iconButtonClass}
      >
        <MoreHorizontal strokeWidth={1.75} aria-hidden />
      </button>
      {open ? (
        <div
          ref={list}
          id={id}
          role="menu"
          aria-label={label}
          className="absolute end-0 top-full z-20 mt-1 flex w-max min-w-[180px] flex-col rounded-md border border-border bg-card py-1 shadow-lg"
          onKeyDown={(event) => {
            const items = Array.from(event.currentTarget.children) as HTMLElement[];
            const to = stepOf(event.key, items.indexOf(event.target as HTMLElement), items.length - 1);
            if (to !== null) items[to].focus();
            else if (event.key === "Escape") close();
            else if (event.key === "Tab") return setOpen(false);
            else return;
            event.preventDefault();
          }}
        >
          {actions.map(({ label: name, destructive, onChoose }) => (
            <button
              key={name}
              type="button"
              role="menuitem"
              tabIndex={-1}
              onClick={() => {
                close();
                onChoose();
              }}
              className={cn(
                "flex h-11 items-center px-3.5 text-start text-small font-medium hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
                destructive ? "text-destructive" : "text-foreground",
              )}
            >
              {name}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
