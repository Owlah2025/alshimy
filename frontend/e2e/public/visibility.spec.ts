import fs from "node:fs";
import path from "node:path";
import { signedInAdmin } from "./admin-api";
import { EXAM_TEXT, lessonID, PUBLIC_PAGES, SECRET_ID, SECRET_TEXT, SHUJA, TAWHID } from "./pages";
import { STUDENT } from "../session/principals";
import { signInWithSeededSession } from "../session/sign-in";
import { inOneOrder } from "../../src/lib/api/e2e-page-data";
import { expect, test } from "./test";

/**
 * US1 — only published content is public (FR-001, FR-002, FR-004, SC-003), in the pages as they are
 * sent: text, metadata and structured data are all in the source. It runs on the production build,
 * where a page that is wrongly served from a stored copy shows itself (research R3).
 */

/** Records of the seed that no visitor may see. */
const SECRET_ADDRESSES = [
  "/series/SECRET-series-draft",
  "/series/SECRET-series-hidden",
  "/series/SECRET-series-deleted",
  "/series/SECRET-series-hidden/1",
  `/series/${TAWHID.slug}/25`,
  `/series/${TAWHID.slug}/26`,
  `/series/${TAWHID.slug}/27`,
  "/lectures/SECRET-item-draft",
  "/lectures/SECRET-item-hidden",
  "/lectures/SECRET-item-deleted",
  "/category/SECRET-علم",
  "/exams/SECRET-series-draft",
  "/exams/SECRET-series-hidden",
  "/exams/SECRET-series-deleted",
];

test("no public page says anything of a secret record", async ({ request }) => {
  const pages = [...PUBLIC_PAGES.map((page) => page.path), `/series/${TAWHID.slug}`, `/series/${TAWHID.slug}/24`, "/sitemap.xml"];
  for (const address of pages) {
    const source = await (await request.get(address)).text();
    expect(source.includes(SECRET_TEXT), `${address} shows a secret text`).toBe(false);
    expect(source.includes(SECRET_ID), `${address} shows a secret id or file`).toBe(false);
  }
});

// Research R11: a question leaves the server only inside a started attempt (FR-023).
test("no public page says anything of an exam but its numbers", async ({ request }) => {
  const pages = [
    ...PUBLIC_PAGES.map((page) => page.path),
    `/series/${SHUJA.slug}`,
    `/series/${SHUJA.slug}/1`,
    `/exams/${SHUJA.slug}`,
    "/sitemap.xml",
    `/api/v1/search?q=${encodeURIComponent("سؤال تجريبي 1")}`,
    `/api/v1/exams`,
    `/api/v1/exams/${SHUJA.slug}`,
  ];
  for (const address of pages) {
    const source = await (await request.get(address)).text();
    // The search repeats the words itself.
    const said = address.includes("/search?") ? source.replace('"query":"سؤال تجريبي 1"', "") : source;
    expect(said.match(EXAM_TEXT)?.[0], address).toBeUndefined();
  }
});

test("the address of a secret record is an unknown address", async ({ request }) => {
  for (const address of [...SECRET_ADDRESSES, "/series/لا-يوجد", `/series/${TAWHID.slug}/999`, "/not-a-page"]) {
    expect((await request.get(address)).status(), address).toBe(404);
  }
});

test("both kinds of unknown address show the same page inside the site", async ({ page }) => {
  for (const address of ["/not-a-page", "/series/SECRET-series-hidden", `/series/${TAWHID.slug}/26`]) {
    await page.goto(address);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("هذه الصفحة غير موجودة");
    await expect(page.getByTestId("not-found")).toBeVisible();
    await expect(page.getByTestId("desktop-header")).toBeVisible();
    await expect(page.getByRole("contentinfo")).toBeVisible();
  }
});

test("a malformed address is an unknown address", async ({ request }) => {
  for (const address of [`/series/${TAWHID.slug}/03`, `/series/${TAWHID.slug}/three`, `/series/${TAWHID.slug}/-1`, "/series/a%00b", "/lectures/a%00b", "/category/a%00b", "/lectures?page=0", "/lectures?page=2"]) {
    expect((await request.get(address)).status(), address).toBe(404);
  }
});

/** Every change of state an admin can make, in the order the server allows (002), and what a visitor then gets. */
const STATES = [
  ["hidden", 404],
  ["draft", 404],
  ["published", 200],
] as const;

test("a change of the admin shows on the next load", async ({ page }) => {
  const series = `/series/${SHUJA.slug}`;
  const lesson = `${series}/2`;
  const status = async (address: string) => (await page.goto(address))?.status();

  expect(await status(series)).toBe(200);
  expect(await status(lesson)).toBe(200);
  const admin = await signedInAdmin();
  try {
    const record = `/items/${lessonID(4, 2)}`;
    for (const [state, expected] of STATES) {
      await admin.change("POST", record, "/state", { state });
      expect(await status(lesson), `the lesson is ${state}`).toBe(expected);
      expect(await status(series), "its series stays").toBe(200);
    }
    await admin.change("DELETE", record);
    expect(await status(lesson), "the lesson is deleted").toBe(404);
    await admin.restore(record);
    expect(await status(lesson), "the lesson is restored").toBe(200);

    // The lessons of a hidden series are still "published" in their own rows: the rule asks for both.
    const parent = `/series/${SHUJA.id}`;
    for (const [state, expected] of STATES) {
      await admin.change("POST", parent, "/state", { state });
      expect(await status(series), `the series is ${state}`).toBe(expected);
      expect(await status(lesson), `its series is ${state}`).toBe(expected);
    }
    await admin.change("DELETE", parent);
    expect(await status(series), "the series is deleted").toBe(404);
    expect(await status(lesson), "its series is deleted").toBe(404);
    await admin.restore(parent);
    expect(await status(series), "the series is restored").toBe(200);
    expect(await status(lesson), "its lesson is back").toBe(200);
  } finally {
    await admin.close();
  }
});

test("a hidden lesson leaves the site map on the next load", async ({ request }) => {
  const listed = async () => {
    const response = await request.get("/sitemap.xml");
    expect(response.status()).toBe(200);
    return (await response.text()).includes(`/series/${encodeURIComponent(SHUJA.slug)}/2</loc>`);
  };
  expect(await listed()).toBe(true);
  const admin = await signedInAdmin();
  try {
    const record = `/items/${lessonID(4, 2)}`;
    for (const [state, status] of STATES) {
      await admin.change("POST", record, "/state", { state });
      expect(await listed(), `the lesson is ${state}`).toBe(status === 200);
    }
  } finally {
    await admin.close();
  }
});

test("a public page asks for no session, and is the same for everyone", async ({ browser, page }) => {
  test.setTimeout(90_000);
  const student = await browser.newContext();
  await signInWithSeededSession(student, STUDENT);
  const asked: string[] = [];
  page.on("request", (request) => {
    const from = new URL(page.url()).pathname;
    if (new URL(request.url()).pathname.startsWith("/api/v1/session")) asked.push(from);
  });
  for (const { path: address } of PUBLIC_PAGES) {
    await page.goto(address, { waitUntil: "networkidle" });
    const [signedOut, signedIn] = await Promise.all([page.request.get(address), student.request.get(address)]);
    expect(inOneOrder(await signedIn.text()), address).toEqual(inOneOrder(await signedOut.text()));
  }
  expect(asked).toEqual([]);
  await student.close();
});

test("no public page is made ahead of its visit", () => {
  const manifest = path.join(__dirname, "..", "..", ".next", "prerender-manifest.json");
  const { routes, dynamicRoutes } = JSON.parse(fs.readFileSync(manifest, "utf-8")) as Record<string, Record<string, unknown>>;
  const stored = [...Object.keys(routes), ...Object.keys(dynamicRoutes)];
  expect(stored, "the build stores no page at all: this test would prove nothing").toContain("/auth/login");
  const patterns = PUBLIC_PAGES.map((page) => `/${page.file.replace(/\/?page\.tsx$/, "")}`);
  expect(stored.filter((route) => [...patterns, "/sitemap.xml", "/_not-found"].includes(route))).toEqual([]);
});
