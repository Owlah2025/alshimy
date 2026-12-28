"use client";

import * as React from "react";
import { Check } from "lucide-react";
import type { FilmLevel } from "@/lib/api/public-types";
import { qualityChoices, shownQuality, type Quality } from "@/lib/player/quality-state";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.player.quality;

/** The pill of the speed (32px high in a 44px target), for what stands beside it. */
export const pill =
  "relative inline-flex h-8 items-center gap-1.5 rounded-pill border border-sh-gold-500 px-3.5 text-caption font-semibold text-sh-gold-300 after:absolute after:-inset-y-1.5 after:inset-x-0 after:content-[''] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300 lg:h-[34px] lg:text-sm";

/** The step of an arrow or another key through the list; null for a key that has nothing to do with it. */
export function stepOf(key: string, at: number, last: number): number | null {
  if (key === "ArrowDown") return at === last ? 0 : at + 1;
  if (key === "ArrowUp") return at === 0 ? last : at - 1;
  if (key === "Home") return 0;
  if (key === "End") return last;
  return null;
}

/**
 * «الجودة» (D3): a list with one chosen. It opens inside the panel, under the button, so it covers neither the picture
 * nor the page. The arrows move, Escape closes, and the focus goes back to the button. A film with one level leaves
 * nothing to choose, so the button is not there.
 */
export function QualityMenu({ levels, chosen, onChoose }: { levels: readonly FilmLevel[]; chosen: Quality; onChoose: (quality: Quality) => void }) {
  const [open, setOpen] = React.useState(false);
  const button = React.useRef<HTMLButtonElement>(null);
  const list = React.useRef<HTMLDivElement>(null);
  const name = React.useId();
  const choices = qualityChoices(levels);
  const shown = shownQuality(chosen, levels);
  React.useEffect(() => {
    if (open) list.current?.querySelector<HTMLElement>('[aria-checked="true"]')?.focus({ preventScroll: true });
  }, [open]);
  if (choices.length === 0) return null;

  const close = () => {
    setOpen(false);
    button.current?.focus({ preventScroll: true });
  };
  return (
    <>
      <button
        ref={button}
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? name : undefined}
        onClick={() => setOpen(!open)}
        className={pill}
      >
        {words.button(shown)}
      </button>
      {open ? (
        // A line of its own: on a desktop there would be room for the list beside the buttons.
        <div className="order-last flex w-full justify-center">
          <div
            ref={list}
            id={name}
            role="menu"
            aria-label={words.label}
            className="mt-1 flex w-full max-w-[320px] flex-col rounded-md border border-on-navy-border py-1"
            onKeyDown={(event) => {
              const items = Array.from(event.currentTarget.children) as HTMLElement[];
              const to = stepOf(event.key, items.indexOf(event.target as HTMLElement), items.length - 1);
              if (to !== null) items[to].focus();
              else if (event.key === "Escape") close();
              else if (event.key === "Tab") return setOpen(false);
              else return;
              // The keys of the list are not the keys of the player.
              event.preventDefault();
              event.stopPropagation();
            }}
          >
            {choices.map((quality) => (
              <button
                key={quality}
                type="button"
                role="menuitemradio"
                aria-checked={quality === shown}
                tabIndex={quality === shown ? 0 : -1}
                onClick={() => {
                  onChoose(quality);
                  close();
                }}
                className="flex h-11 items-center gap-2.5 rounded-sm px-3 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-sh-gold-300"
              >
                <Check className={cn("size-4 text-sh-gold-300", quality !== shown && "invisible")} strokeWidth={2.5} aria-hidden />
                {words.choice(quality, levels.at(-1)?.lines === quality)}
              </button>
            ))}
          </div>
        </div>
      ) : null}
    </>
  );
}
