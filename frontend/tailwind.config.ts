import type { Config } from "tailwindcss";
import plugin from "tailwindcss/plugin";

/**
 * alshimy Tailwind config (`docs/product/DESIGN_SYSTEM.md` §2–§4).
 *
 * Two colour layers:
 *  - Semantic shadcn tokens (background/foreground/primary/…) as HSL channel triplets, so opacity
 *    modifiers and dark mode work. Light and dark values live in `src/app/globals.css`.
 *  - The raw brand ramp under `sh.*` (§2.1) for brand surfaces (navy bands, gold accents, tints)
 *    where the semantic set does not fit.
 *
 * Component tokens the prototype draws that are neither (the switch track, the badge tints) are
 * named HSL variables in `globals.css`, exposed here by name.
 *
 * Never hardcode a hex in a component — reach for a token here.
 */
const hsl = (variable: string) => `hsl(var(--${variable}))`;

const config: Config = {
  darkMode: "class",
  content: ["./src/app/**/*.{ts,tsx}", "./src/components/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        border: hsl("border"),
        input: hsl("input"),
        ring: hsl("ring"),
        background: hsl("background"),
        foreground: hsl("foreground"),
        primary: { DEFAULT: hsl("primary"), foreground: hsl("primary-foreground") },
        secondary: { DEFAULT: hsl("secondary"), foreground: hsl("secondary-foreground") },
        destructive: { DEFAULT: hsl("destructive"), foreground: hsl("destructive-foreground") },
        muted: { DEFAULT: hsl("muted"), foreground: hsl("muted-foreground") },
        accent: { DEFAULT: hsl("accent"), foreground: hsl("accent-foreground") },
        popover: { DEFAULT: hsl("popover"), foreground: hsl("popover-foreground") },
        card: { DEFAULT: hsl("card"), foreground: hsl("card-foreground") },
        // Component tokens (globals.css).
        "button-outline": { DEFAULT: hsl("button-outline"), foreground: hsl("button-outline-foreground") },
        switch: { on: hsl("switch-on"), off: hsl("switch-off") },
        heading: hsl("heading"),
        "nav-muted": hsl("nav-muted"),
        chevron: hsl("chevron"),
        "table-line": hsl("table-line"),
        "on-navy": { muted: hsl("on-navy-muted"), border: hsl("on-navy-border") },
        badge: {
          ongoing: hsl("badge-ongoing"),
          "ongoing-foreground": hsl("badge-ongoing-foreground"),
          completed: hsl("badge-completed"),
          "completed-foreground": hsl("badge-completed-foreground"),
          category: hsl("badge-category"),
          "category-foreground": hsl("badge-category-foreground"),
          award: hsl("badge-award"),
          "award-foreground": hsl("badge-award-foreground"),
          youtube: hsl("badge-youtube"),
          "youtube-foreground": hsl("badge-youtube-foreground"),
        },
        // Brand ramp — DESIGN_SYSTEM.md §2.1.
        sh: {
          // The ground of a video before it plays (Main, Lesson artboards).
          "navy-950": "#0B1626",
          "navy-900": "#13263D",
          "navy-700": "#1F3B5C",
          "navy-50": "#EEF2F7",
          "gold-500": "#B8935A",
          "gold-300": "#D9C29A",
          "gold-50": "#F7F0E4",
          "gold-700": "#7A5E33",
          ivory: "#F6F4EF",
          "sand-200": "#E6E0D4",
          "sand-300": "#D5CDBD",
          "ink-900": "#1A2230",
          "ink-600": "#4E5868",
          "ink-500": "#5F6876",
          success: "#17603B",
          "success-soft": "#E7F4EC",
          live: "#B42318",
        },
      },
      fontFamily: {
        // Amiri, for headings and names only — never for UI controls (§3).
        display: ["var(--font-display)", "serif"],
        // IBM Plex Sans Arabic, for everything else.
        body: ["var(--font-body)", "system-ui", "sans-serif"],
        sans: ["var(--font-body)", "system-ui", "sans-serif"],
      },
      fontSize: {
        // The type scale of §3, as [size, line-height].
        display: ["40px", { lineHeight: "1.45" }],
        h1: ["32px", { lineHeight: "1.35" }],
        h2: ["22px", { lineHeight: "1.4" }],
        title: ["16px", { lineHeight: "1.6" }],
        body: ["16px", { lineHeight: "1.8" }],
        small: ["14px", { lineHeight: "1.7" }],
        caption: ["13px", { lineHeight: "1.6" }],
      },
      borderRadius: {
        // §4: badges · buttons, inputs · cards, list groups · hero panels, sheets · chips, toggles.
        sm: "6px",
        md: "8px",
        lg: "12px",
        xl: "20px",
        pill: "999px",
      },
      boxShadow: {
        // Almost none (§4): cards use a 1px border. Navy-tinted, for popovers and sheets.
        sm: "0 1px 2px rgba(19,38,61,0.06)",
        md: "0 4px 12px rgba(19,38,61,0.08)",
        lg: "0 12px 32px rgba(19,38,61,0.12)",
      },
      transitionTimingFunction: {
        "out-soft": "cubic-bezier(0.16,1,0.3,1)",
      },
      transitionDuration: {
        fast: "120ms",
        base: "200ms",
        slow: "320ms",
      },
      maxWidth: {
        container: "1200px",
      },
      keyframes: {
        "accordion-down": {
          from: { height: "0" },
          to: { height: "var(--radix-accordion-content-height)" },
        },
        "accordion-up": {
          from: { height: "var(--radix-accordion-content-height)" },
          to: { height: "0" },
        },
      },
      animation: {
        "accordion-down": "accordion-down 200ms cubic-bezier(0.16,1,0.3,1)",
        "accordion-up": "accordion-up 200ms cubic-bezier(0.16,1,0.3,1)",
      },
    },
  },
  plugins: [
    require("tailwindcss-animate"),
    // What does nothing without JavaScript is not shown without it (spec 003, FR-033).
    plugin(({ addVariant }) => addVariant("no-js", "@media (scripting: none)")),
  ],
};

export default config;
