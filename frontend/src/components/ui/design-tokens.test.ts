import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";

/**
 * Design-token guarantees worth asserting rather than commenting: that components use tokens only,
 * and that the token pairs the site paints clear WCAG AA.
 *
 * `--muted-foreground` is the colour of every secondary line in the site — captions, field hints,
 * empty-state descriptions. `DESIGN_SYSTEM.md` §2.2 sets it at 5.1:1 on the page and 5.6:1 on a
 * card; the lowest pair in the palette.
 *
 * A contrast ratio is arithmetic on two numbers that live in one file, so it can be proved here
 * without a browser and cannot silently regress the next time someone reaches for a lighter grey.
 */

function frontendRoot(): string {
  return process.cwd().endsWith("/frontend") ? process.cwd() : path.join(process.cwd(), "frontend");
}

/* ---------------------------------------------------------------- tokens only */

/**
 * Constitution II: components use the design tokens only. A hex colour anywhere under
 * `src/components` — in a class name, a style, an SVG attribute, a comment or a test — is a colour
 * that bypassed the token layer, so the guard reads every file and allows none. Colours live in
 * `tailwind.config.ts` (the `sh.*` ramp) and `src/app/globals.css` (the HSL variables).
 *
 * An HTML numeric character reference (an ampersand, a hash and digits) is not a colour and is not
 * matched.
 */
const HEX_COLOUR = /(?<!&)#[0-9a-fA-F]{3,8}\b/g;

function filesUnder(dir: string): string[] {
  const found: string[] = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) found.push(...filesUnder(full));
    else found.push(full);
  }
  return found;
}

test("no file under src/components contains a hex colour", () => {
  const root = frontendRoot();
  const components = path.join(root, "src", "components");
  const offenders: string[] = [];
  for (const file of filesUnder(components)) {
    const lines = fs.readFileSync(file, "utf8").split("\n");
    lines.forEach((line, index) => {
      for (const match of line.matchAll(HEX_COLOUR)) {
        offenders.push(`${path.relative(root, file)}:${index + 1}: ${match[0]}`);
      }
    });
  }
  assert.deepEqual(
    offenders,
    [],
    "hex colours bypass the design tokens; use an sh.* or semantic token:\n" + offenders.join("\n"),
  );
});

test("the guard itself recognises the shapes a hex colour takes", () => {
  // Built from parts, so this file does not itself contain the literals it is about.
  for (const colour of ["fff", "FFFF", "1F3B5C", "1f3b5c80"].map((digits) => `#${digits}`)) {
    assert.ok(new RegExp(HEX_COLOUR.source).test(`color: ${colour};`), `${colour} was not recognised`);
  }
  for (const text of ["href=\"#main\"", `&${"#"}1234;`, "step #2"]) {
    assert.ok(!new RegExp(HEX_COLOUR.source).test(text), `${text} was taken for a colour`);
  }
});

function stylesheet(): string {
  const root = process.cwd().endsWith("/frontend")
    ? process.cwd()
    : path.join(process.cwd(), "frontend");
  return fs.readFileSync(path.join(root, "src/app/globals.css"), "utf8");
}

/**
 * Reads a token from the `:root` block specifically.
 *
 * Scoped on purpose: the same names are redeclared under the dark theme further down the file, and
 * a naive first-match would silently measure the wrong pair.
 */
function lightToken(css: string, name: string): [number, number, number] {
  const root = css.slice(css.indexOf(":root"), css.indexOf(".dark"));
  const match = root.match(
    new RegExp(`--${name}:\\s*([\\d.]+)\\s+([\\d.]+)%\\s+([\\d.]+)%`),
  );
  assert.ok(match, `--${name} was not found in the light theme`);
  return [Number(match![1]), Number(match![2]) / 100, Number(match![3]) / 100];
}

function hslToRgb([h, s, l]: [number, number, number]): [number, number, number] {
  const c = (1 - Math.abs(2 * l - 1)) * s;
  const x = c * (1 - Math.abs(((h / 60) % 2) - 1));
  const m = l - c / 2;
  const [r, g, b] =
    h < 60
      ? [c, x, 0]
      : h < 120
        ? [x, c, 0]
        : h < 180
          ? [0, c, x]
          : h < 240
            ? [0, x, c]
            : h < 300
              ? [x, 0, c]
              : [c, 0, x];
  return [(r + m) * 255, (g + m) * 255, (b + m) * 255];
}

/** WCAG relative luminance, then the WCAG contrast ratio. */
function luminance(rgb: [number, number, number]): number {
  const [r, g, b] = rgb.map((channel) => {
    const value = channel / 255;
    return value <= 0.03928
      ? value / 12.92
      : Math.pow((value + 0.055) / 1.055, 2.4);
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: [number, number, number], b: [number, number, number]): number {
  const [high, low] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (high + 0.05) / (low + 0.05);
}

function ratio(css: string, foreground: string, background: string): number {
  return contrast(
    hslToRgb(lightToken(css, foreground)),
    hslToRgb(lightToken(css, background)),
  );
}

test("secondary text meets AA on both surfaces it is painted on", () => {
  const css = stylesheet();
  for (const surface of ["background", "card"]) {
    const measured = ratio(css, "muted-foreground", surface);
    assert.ok(
      measured >= 4.5,
      `--muted-foreground on --${surface} is ${measured.toFixed(2)}:1, under the 4.5:1 AA minimum`,
    );
  }
});

/**
 * Contrast is only half of it. A secondary colour that passes AA by approaching the primary one has
 * fixed a contrast failure by destroying the type hierarchy.
 */
test("secondary text stays clearly subordinate to primary text", () => {
  const css = stylesheet();
  const secondary = ratio(css, "muted-foreground", "background");
  const primary = ratio(css, "foreground", "background");
  assert.ok(
    primary > secondary * 2,
    `primary text is ${primary.toFixed(2)}:1 against secondary's ${secondary.toFixed(2)}:1; ` +
      "secondary is no longer visibly subordinate",
  );
});

/* ---------------------------------------------------------------- success */

/**
 * The success colour (`sh.success`) is painted as text: the "مكتملة" badge on its soft
 * ground, and success notes on cards. It is a hex in the brand ramp of the Tailwind config, so it is
 * read from there.
 */
function brandHex(name: string): [number, number, number] {
  const root = process.cwd().endsWith("/frontend")
    ? process.cwd()
    : path.join(process.cwd(), "frontend");
  const config = fs.readFileSync(path.join(root, "tailwind.config.ts"), "utf8");
  const match = config.match(
    new RegExp(`["']?${name}["']?:\\s*["']#([0-9a-fA-F]{6})["']`),
  );
  assert.ok(match, `the brand ramp has no ${name}`);
  const hex = match![1];
  return [
    parseInt(hex.slice(0, 2), 16),
    parseInt(hex.slice(2, 4), 16),
    parseInt(hex.slice(4, 6), 16),
  ];
}

/** A theme surface, read from whichever block actually defines it. */
function themeToken(
  css: string,
  name: string,
  theme: "light" | "dark",
): [number, number, number] {
  const block =
    theme === "light"
      ? css.slice(css.indexOf(":root"), css.indexOf(".dark"))
      : css.slice(css.indexOf(".dark"));
  const match = block.match(
    new RegExp(`--${name}:\\s*([\\d.]+)\\s+([\\d.]+)%\\s+([\\d.]+)%`),
  );
  assert.ok(match, `--${name} was not found in the ${theme} theme`);
  return hslToRgb([Number(match![1]), Number(match![2]) / 100, Number(match![3]) / 100]);
}

test("success as text meets AA on every light ground it is painted on", () => {
  const css = stylesheet();
  const success = brandHex("success");
  const grounds: [string, [number, number, number]][] = [
    ["the soft success ground it is paired with", brandHex("success-soft")],
    ["a card", themeToken(css, "card", "light")],
    ["the page", themeToken(css, "background", "light")],
  ];
  for (const [where, ground] of grounds) {
    const measured = contrast(success, ground);
    assert.ok(
      measured >= 4.5,
      `sh-success on ${where} is ${measured.toFixed(2)}:1, under the 4.5:1 AA minimum`,
    );
  }
});

/** Success must still read as success, not as ink that happens to pass. */
test("success stays green and stays distinguishable from body text", () => {
  const css = stylesheet();
  const [r, g, b] = brandHex("success");
  assert.ok(g > r * 2 && g > b, `sh-success is rgb(${r}, ${g}, ${b}), which is not green`);
  const onCard = contrast(brandHex("success"), themeToken(css, "card", "light"));
  const bodyOnCard = contrast(
    themeToken(css, "foreground", "light"),
    themeToken(css, "card", "light"),
  );
  assert.ok(
    bodyOnCard > onCard,
    `success text is ${onCard.toFixed(2)}:1 against body text's ${bodyOnCard.toFixed(2)}:1; ` +
      "a status colour must not outweigh the prose around it",
  );
});

/**
 * `sh-success` is proved above against light grounds only. On the dark theme's card it measures
 * under 3:1, so a usage that paints it there must say what the dark theme uses instead (a `dark:`
 * class on the same line); this keeps every usage on the side of the proof.
 */
test("success text is never left on the dark theme's surfaces unproven", () => {
  const root = process.cwd().endsWith("/frontend")
    ? process.cwd()
    : path.join(process.cwd(), "frontend");
  const offenders: string[] = [];
  const walk = (dir: string) => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        walk(full);
        continue;
      }
      if (!/\.tsx?$/.test(entry.name) || entry.name.includes(".test.")) continue;
      const source = fs.readFileSync(full, "utf8");
      for (const line of source.split("\n")) {
        if (!/\btext-sh-success\b/.test(line)) continue;
        if (/\bdark:text-/.test(line)) continue;
        offenders.push(`${path.relative(root, full)}: ${line.trim()}`);
      }
    }
  };
  walk(path.join(root, "src"));
  assert.deepEqual(
    offenders,
    [],
    "success text appears with no dark-theme colour:\n" + offenders.join("\n"),
  );
});

/* ---------------------------------------------------------------- component tokens */

/**
 * A token from any block of a theme. Component tokens live in their own `:root` and `.dark`
 * blocks after the §2.2 set, so every block of the theme is searched, last declaration winning.
 */
function anyThemeToken(css: string, name: string, theme: "light" | "dark"): [number, number, number] {
  const selector = theme === "light" ? ":root" : ".dark";
  const blocks = [...css.matchAll(/(:root|\.dark)\s*\{([^}]*)\}/g)]
    .filter((match) => match[1] === selector)
    .map((match) => match[2]);
  let found: RegExpMatchArray | null = null;
  for (const block of blocks) {
    const match = block.match(new RegExp(`--${name}:\\s*([\\d.]+)\\s+([\\d.]+)%\\s+([\\d.]+)%`));
    if (match) found = match;
  }
  assert.ok(found, `--${name} was not found in the ${theme} theme`);
  return hslToRgb([Number(found![1]), Number(found![2]) / 100, Number(found![3]) / 100]);
}

test("every badge's text meets AA on its ground, in both themes", () => {
  const css = stylesheet();
  for (const theme of ["light", "dark"] as const) {
    for (const badge of ["ongoing", "completed", "category"]) {
      const measured = contrast(
        anyThemeToken(css, `badge-${badge}-foreground`, theme),
        anyThemeToken(css, `badge-${badge}`, theme),
      );
      assert.ok(measured >= 4.5, `the ${theme} ${badge} badge is ${measured.toFixed(2)}:1, under 4.5:1`);
    }
    // The award badge is an outline: its text sits on the card.
    const award = contrast(
      anyThemeToken(css, "badge-award-foreground", theme),
      anyThemeToken(css, "card", theme),
    );
    assert.ok(award >= 4.5, `the ${theme} award badge is ${award.toFixed(2)}:1 on a card, under 4.5:1`);
  }
});
