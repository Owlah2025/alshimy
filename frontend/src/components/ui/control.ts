/**
 * The one set of form-control surfaces, shared by `Input`, `Select` and `Textarea`, so the three
 * controls cannot drift apart: a select beside an input on the same row has the same height,
 * radius, border colour and focus ring.
 *
 * Plain strings rather than a `cva` definition, so this module has no runtime dependency and can be
 * asserted directly in the unit lane — the guarantee it makes is exactly the kind that is worth a
 * test and worthless as a comment.
 */
export type ControlSize = "default" | "sm" | "auto";

/**
 * The field of the Tokens and Ask artboards: a 1px `--input` border (sand-300 in light), 8px
 * corners, the card surface, 16px IBM Plex Sans Arabic, placeholder in the muted text colour, no
 * shadow, and a 2px focus ring in the ring colour 1px off the edge.
 */
const CONTROL_BASE =
  "w-full rounded-md border border-input bg-card font-body text-foreground outline-none transition-[border-color,box-shadow] duration-fast placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-1 focus-visible:ring-offset-background disabled:cursor-not-allowed disabled:opacity-60";

/**
 * `sm` is the operational density. The default height suits a form with four fields and room to
 * breathe; a filter row above a table of forty rows does not have that room, and the previous answer
 * on those screens was a bespoke `p-2 text-xs` control rather than a smaller version of the real one.
 *
 * It stays a 44px touch target, and `text-sm` is its floor: `text-xs` on a field makes iOS Safari
 * zoom the viewport when it takes focus.
 */
const CONTROL_SIZE: Record<ControlSize, string> = {
  /** 48px high, 14px inline padding (the Ask artboard's inputs). */
  default: "h-12 px-[14px] text-base",
  sm: "h-11 px-3 text-sm",
  /** Height comes from the content — for `<textarea>`: 12px × 14px padding. */
  auto: "px-[14px] py-3 text-base",
};

export function controlClasses(controlSize: ControlSize = "default"): string {
  return `${CONTROL_BASE} ${CONTROL_SIZE[controlSize]}`;
}
