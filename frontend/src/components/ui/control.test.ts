import assert from "node:assert/strict";
import test from "node:test";
import { controlClasses } from "./control";

/**
 * The field of the Tokens and Ask artboards (`design/prototype/Ask.dc.html`): 48px high, 14px
 * inline padding, 1px input-coloured border, 8px corners, the card surface, 16px text, a focus
 * outline 1px off the edge. Pinned here because the point of `control.ts` is that `Input`, `Select`
 * and `Textarea` cannot drift apart, or away from the prototype.
 */
const PROTOTYPE_FIELD = [
  "h-12",
  "px-[14px]",
  "w-full",
  "rounded-md",
  "border",
  "border-input",
  "bg-card",
  "font-body",
  "text-base",
  "text-foreground",
  "placeholder:text-muted-foreground",
  "focus-visible:ring-2",
  "focus-visible:ring-ring",
  "focus-visible:ring-offset-1",
  "disabled:cursor-not-allowed",
];

test("the default control is the prototype's field", () => {
  const classes = new Set(controlClasses("default").split(/\s+/));
  const missing = PROTOTYPE_FIELD.filter((name) => !classes.has(name));
  assert.deepEqual(missing, [], "the default control no longer matches the prototype's field");
  assert.ok(!classes.has("shadow-sm"), "the prototype's field has no shadow (§4)");
});

test("every control size keeps the focus ring and the token-based surface", () => {
  for (const controlSize of ["default", "sm", "auto"] as const) {
    const classes = new Set(controlClasses(controlSize).split(/\s+/));
    assert.ok(classes.has("focus-visible:ring-2"), `${controlSize} lost its focus ring`);
    assert.ok(classes.has("border-input"), `${controlSize} stopped using the border token`);
    assert.ok(classes.has("bg-card"), `${controlSize} stopped using the surface token`);
  }
});

test("the compact control stays a 44px touch target", () => {
  const classes = controlClasses("sm").split(/\s+/);
  assert.ok(classes.includes("h-11"), "the sm control is shorter than a 44px touch target");
});

/**
 * Below `text-sm`, iOS Safari zooms the viewport when the field takes focus, which leaves the reader
 * scrolled sideways into a control they cannot see the rest of.
 */
test("the compact control does not go below the size iOS zooms at", () => {
  const classes = controlClasses("sm").split(/\s+/);
  assert.ok(classes.includes("text-sm"), "the sm control must stay at text-sm");
  assert.ok(!classes.includes("text-xs"), "text-xs on an input triggers iOS focus zoom");
});
