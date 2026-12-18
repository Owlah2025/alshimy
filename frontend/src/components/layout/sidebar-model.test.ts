import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { ar } from "../../lib/i18n/dictionaries/ar";
import { en } from "../../lib/i18n/dictionaries/en";
import { roleWorkspaceNavigation } from "./role-workspace-navigation";
import {
  currentEntryHref,
  groupAdminNavigation,
  readPinned,
  SIDEBAR_PIN_ATTRIBUTE,
  SIDEBAR_PIN_BOOTSTRAP,
  SIDEBAR_PIN_STORAGE_KEY,
  writePinned,
} from "./sidebar-model";

function readSource(relative: string): string {
  let directory = process.cwd();
  while (!fs.existsSync(path.join(directory, "src", "components", "layout"))) {
    const parent = path.dirname(directory);
    if (parent === directory) throw new Error("frontend root not found");
    directory = parent;
  }
  return fs.readFileSync(path.join(directory, "src", relative), "utf8");
}

test("the current entry is the longest one the page sits under, on segment boundaries", () => {
  const admin = roleWorkspaceNavigation("ADMIN", "en").map((item) => item.href);
  assert.equal(currentEntryHref("/en/admin", admin), "/en/admin");
  assert.equal(currentEntryHref("/en/admin/users/7d1c", admin), "/en/admin/users");
  assert.equal(currentEntryHref("/en/admin/media/failures", admin), "/en/admin/media/failures");
  // course-access is not a child of courses, and the courses review is not a child of the catalog.
  assert.equal(currentEntryHref("/en/admin/course-access", admin), "/en/admin/course-access");
  assert.equal(currentEntryHref("/en/admin/courses/1/review", admin), "/en/admin/courses");
  assert.equal(currentEntryHref("/en/admin/users/", admin), "/en/admin/users");
  assert.equal(currentEntryHref("/en/instructor", admin), null);

  const instructor = roleWorkspaceNavigation("INSTRUCTOR", "ar").map((item) => item.href);
  assert.equal(currentEntryHref("/ar/instructor/courses/abc", instructor), "/ar/instructor/courses");
  assert.equal(currentEntryHref("/ar/instructor", instructor), "/ar/instructor");
});

test("Home is current only on the home page, never as a parent of every page", () => {
  const student = ["/en/learn/dashboard", "/en/learn/history", "/en/catalog", "/"];
  assert.equal(currentEntryHref("/", student), "/");
  assert.equal(currentEntryHref("/en/learn/courses/1", student), null);
  assert.equal(currentEntryHref("/en/catalog/some-course", student), "/en/catalog");
});

test("the Admin workspace is grouped without losing, duplicating or reordering an entry", () => {
  const items = roleWorkspaceNavigation("ADMIN", "en");
  const groups = groupAdminNavigation(items);
  assert.deepEqual(
    groups.map((group) => group.group),
    ["operate", "catalogue", "operations"],
  );
  const flattened = groups.flatMap((group) => group.items);
  assert.equal(flattened.length, items.length);
  assert.deepEqual(new Set(flattened.map((item) => item.key)), new Set(items.map((item) => item.key)));
  for (const group of groups) {
    const order = group.items.map((item) => items.indexOf(item));
    assert.deepEqual(order, [...order].sort((a, b) => a - b), `${group.group} reorders its entries`);
  }
  // The first group is the V3 prototype's Admin sidebar, exactly and in its order; the Activity
  // Center is in it, where after-the-fact oversight starts.
  assert.deepEqual(
    groups[0]!.items.map((item) => item.key),
    ["adminHome", "adminAudit", "courseAccess", "adminCourses", "adminUsers", "academicCatalog"],
  );
});

test("the pin preference survives a reload and a storage that refuses", () => {
  const store = new Map<string, string>();
  const storage = {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => void store.set(key, value),
    removeItem: (key: string) => void store.delete(key),
  };
  assert.equal(readPinned(storage), false);
  writePinned(storage, true);
  assert.equal(store.get(SIDEBAR_PIN_STORAGE_KEY), "1");
  assert.equal(readPinned(storage), true);
  writePinned(storage, false);
  assert.equal(store.has(SIDEBAR_PIN_STORAGE_KEY), false);
  const hostile = {
    getItem: () => {
      throw new Error("denied");
    },
    setItem: () => {
      throw new Error("denied");
    },
    removeItem: () => {
      throw new Error("denied");
    },
  };
  assert.equal(readPinned(hostile), false);
  assert.doesNotThrow(() => writePinned(hostile, true));
  assert.equal(readPinned(null), false);
});

test("the head script pins the sidebar before paint only for a stored pin", () => {
  for (const stored of [null, "1", "0"]) {
    const attributes = new Map<string, string>();
    const sandbox = {
      window: { localStorage: { getItem: (key: string) => (key === SIDEBAR_PIN_STORAGE_KEY ? stored : null) } },
      document: { documentElement: { setAttribute: (name: string, value: string) => attributes.set(name, value) } },
    };
    new Function("window", "document", SIDEBAR_PIN_BOOTSTRAP)(sandbox.window, sandbox.document);
    assert.equal(attributes.get(SIDEBAR_PIN_ATTRIBUTE), stored === "1" ? "true" : undefined, `stored ${stored}`);
  }
  // A storage that throws leaves the page unpinned instead of breaking the head.
  assert.doesNotThrow(() =>
    new Function("window", "document", SIDEBAR_PIN_BOOTSTRAP)(
      { localStorage: { getItem: () => { throw new Error("denied"); } } },
      { documentElement: { setAttribute: () => undefined } },
    ),
  );
});

test("every role works in the one sidebar frame, with hover, focus, pin and a phone drawer", () => {
  const sidebar = readSource("components/layout/app-sidebar.tsx");
  // Widens on hover and on keyboard focus, over the page rather than pushing it.
  assert.match(sidebar, /group-data-\[pointer-open=true\]\/sidebar:w-\[248px\]/);
  // A moving pointer, not CSS :hover: a cursor resting where the rail loads must not open it.
  assert.doesNotMatch(sidebar, /group-hover\/sidebar:/);
  assert.match(sidebar, /onPointerMove=/);
  assert.match(sidebar, /onPointerLeave=\{\(\) => setPointerOpen\(false\)\}/);
  // The current entry is brought into view by scrolling the list, not the entry.
  assert.doesNotMatch(sidebar, /scrollIntoView/);
  assert.match(sidebar, /group-has-\[:focus-visible\]\/sidebar:w-\[248px\]/);
  // Keyboard focus, not any focus: a mouse click on a row must not hold the rail open.
  assert.doesNotMatch(sidebar, /group-focus-within\/sidebar:/);
  assert.match(sidebar, /absolute inset-y-0 start-0 z-50/);
  // Pinned, it takes its own column instead, keyed on the <html> attribute the head script sets
  // before the first paint, so a pinned sidebar is drawn pinned and never jumps from 68 to 248.
  assert.match(sidebar, /\[html\[data-sidebar-pinned=true\]_&\]:w-\[248px\]/);
  assert.match(sidebar, /aria-pressed=\{pressed\}/);
  const layout = readSource("app/layout.tsx");
  assert.match(layout, /<head>[\s\S]*__html: SIDEBAR_PIN_BOOTSTRAP[\s\S]*<\/head>/);
  // The toggle writes storage and the attribute outside the state updater (no side effect in it).
  assert.match(sidebar, /const next = !pinned;\s*setPinned\(next\);\s*writePinned\(window\.localStorage, next\);/);
  assert.doesNotMatch(sidebar, /setPinned\(\(current\)/);
  // A touch screen has no hover: the sidebar is open as its own column there and needs no pin.
  assert.match(sidebar, /\[@media\(pointer:coarse\)\]:w-\[248px\]/);
  assert.match(sidebar, /\[@media\(pointer:coarse\)\]:opacity-100/);
  assert.match(sidebar, /<li className="\[@media\(pointer:coarse\)\]:hidden">/);
  // Phones get a drawer behind a named menu button, in a banner landmark.
  assert.match(sidebar, /<header className="sticky top-0[^"]*md:hidden">/);
  assert.match(sidebar, /md:hidden/);
  assert.match(sidebar, /aria-label=\{t\.meta\.openMenu\}/);
  assert.match(sidebar, /<SheetContent/);
  // The current page is marked by more than colour.
  assert.match(sidebar, /aria-current=\{isCurrent \? "page" : undefined\}/);
  assert.match(sidebar, /before:bg-primary/);
  assert.match(sidebar, /font-bold/);
  // Labels are hidden by opacity, never removed, so a collapsed rail still names its entries.
  assert.doesNotMatch(sidebar, /hidden=\{!expanded/);
  assert.match(sidebar, /motion-reduce:transition-none/);
  // Logical properties only, so the mirrored Arabic shell needs no second stylesheet.
  assert.doesNotMatch(sidebar, /\b(?:left|right)-0\b|\bm[lr]-|\bp[lr]-|border-[lr]\b/);

  // The drawer slides in from the edge it sits on, in Arabic too.
  const sheet = readSource("components/ui/sheet.tsx");
  assert.match(sheet, /start-0[^"]*rtl:data-\[state=open\]:slide-in-from-right/);
  assert.match(sheet, /end-0[^"]*rtl:data-\[state=open\]:slide-in-from-left/);
  // The rail's brand link keeps its box inside the rail: its hidden wordmark must not lay the link out
  // over the page beside it (an obscured target there, in RTL the lesson breadcrumb).
  assert.match(sidebar, /function BrandLink[\s\S]*?className="inline-flex min-w-0 max-w-full[^"]*overflow-hidden/);

  for (const shell of ["components/layout/role-workspace-shell.tsx", "components/learning/learning-shell.tsx"]) {
    assert.match(readSource(shell), /<AppSidebarShell\b/, `${shell} does not use the unified sidebar`);
  }
});

test("both dictionaries name the sidebar's own controls and Admin groups", () => {
  for (const dictionary of [en, ar]) {
    assert.ok(dictionary.nav.pinSidebar);
    assert.ok(dictionary.nav.unpinSidebar);
    for (const group of ["operate", "catalogue", "operations"] as const) {
      assert.ok(dictionary.nav.sidebarGroups[group], `missing group heading ${group}`);
    }
  }
  assert.notEqual(en.nav.pinSidebar, ar.nav.pinSidebar);
});
