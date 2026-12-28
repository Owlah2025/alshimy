"use client";

import * as React from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import { AdminBrand, AdminLinks } from "@/components/layout/admin-links";
import { strings } from "@/lib/strings";

/**
 * The menu of the admin area below 1024px: the sidebar's own list in a dialog that slides in from the
 * start side. Radix traps focus in it and closes it on Escape and on a tap outside; focus goes back to the button.
 */
export function AdminMenu({
  open,
  onOpenChange,
  button,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  button: React.RefObject<HTMLButtonElement>;
}) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-sh-navy-900/45 data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0" />
        <Dialog.Content
          aria-describedby={undefined}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            button.current?.focus();
          }}
          className="fixed inset-y-0 start-0 z-50 w-[300px] max-w-[85vw] bg-sh-navy-900 text-sh-ivory shadow-lg focus:outline-none data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:duration-base data-[state=open]:duration-slow data-[state=closed]:slide-out-to-right data-[state=open]:slide-in-from-right"
          data-testid="admin-menu"
        >
          <nav aria-label={strings.admin.title} className="flex h-full flex-col gap-1 overflow-y-auto px-3 py-5">
            <div className="flex items-center justify-between pb-[18px] ps-2">
              {/* Not a heading element: h2 would set the second line in Amiri too. */}
              <Dialog.Title asChild>
                <div>
                  <AdminBrand />
                </div>
              </Dialog.Title>
              <Dialog.Close aria-label={strings.admin.closeMenu} className="flex size-11 items-center justify-center rounded-md text-sh-ivory focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300">
                <X className="size-[22px]" strokeWidth={1.75} aria-hidden />
              </Dialog.Close>
            </div>
            <AdminLinks onChoose={() => onOpenChange(false)} />
          </nav>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
