"use client";

import * as React from "react";
import { Menu } from "lucide-react";
import { onDemand } from "@/components/common/on-demand";
import { strings } from "@/lib/strings";

const MenuPanel = onDemand(() => import("./menu-panel").then((file) => file.MenuPanel));

/** The menu button of the phone and tablet header. The menu itself is `menu-panel.tsx`, which comes after the page. */
export function MenuDrawer() {
  const [open, setOpen] = React.useState(false);
  const button = React.useRef<HTMLButtonElement>(null);
  return (
    <>
      <button
        ref={button}
        type="button"
        aria-label={strings.layout.menu}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen(true)}
        className="flex size-11 items-center justify-center rounded-md text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        data-testid="menu-button"
      >
        <Menu className="size-6" strokeWidth={1.75} aria-hidden />
      </button>
      <MenuPanel open={open} onOpenChange={setOpen} button={button} />
    </>
  );
}
