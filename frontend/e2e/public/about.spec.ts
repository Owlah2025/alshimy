import type { Page } from "@playwright/test";
import { ADMIN } from "../session/principals";
import { signInWithSeededSession } from "../session/sign-in";
import { PUBLIC_PAGES, SEEDED_ANSWER } from "./pages";
import { expect, test } from "./test";

/**
 * US8 — «عن الشيخ», and what a page looks like while its settings are empty (FR-031, FR-032, FR-040;
 * research R16). The settings are saved in the admin panel's own form, so its fields are tested too.
 */
test.describe.configure({ mode: "serial" });

const FIELDS = {
  mosque: "اسم المسجد",
  address: "عنوان المسجد",
  map: "رابط المسجد على الخريطة",
  role: "السطر اللي تحت اسم الشيخ في صفحة «عن الشيخ»",
  about: "نبذة عن الشيخ (صفحة «عن الشيخ»)",
} as const;
type Values = Partial<Record<keyof typeof FIELDS, string>>;

let admin: Page;
let seeded: Required<Values> & { facebook: string };

/** A field by its label, whose end may say that it is optional. */
const field = (name: string) => admin.getByRole("textbox", { name: new RegExp(`^${name.replace(/[()]/g, "\\$&")}( \\(اختياري\\))?$`) });

async function save(tab: string, values: Record<string, string>) {
  await admin.goto(`/admin/settings${tab}`);
  for (const [name, value] of Object.entries(values)) await field(name).fill(value);
  await admin.getByRole("button", { name: "حفظ التغييرات" }).click();
  await expect(admin.getByTestId("notice")).toHaveText("اتحفظت التغييرات.");
}
const saveGeneral = (values: Values) =>
  save("", Object.fromEntries(Object.entries(values).map(([key, value]) => [FIELDS[key as keyof typeof FIELDS], value])));
const saveFacebook = (link: string) => save("?tab=channels", { "صفحة فيسبوك": link });

test.beforeAll(async ({ browser }) => {
  admin = await signInWithSeededSession(await browser.newContext(), ADMIN);
  await admin.goto("/admin/settings");
  seeded = { mosque: "", address: "", map: "", role: "", about: "", facebook: "" };
  for (const key of Object.keys(FIELDS) as (keyof typeof FIELDS)[]) seeded[key] = await field(FIELDS[key]).inputValue();
  await admin.goto("/admin/settings?tab=channels");
  seeded.facebook = await field("صفحة فيسبوك").inputValue();
  // The seed fills them all; a second run on settings that were left empty would put back nothing.
  for (const [key, value] of Object.entries(seeded)) expect(value, key).not.toBe("");
});

test.afterAll(async () => {
  const { facebook, ...general } = seeded;
  await saveGeneral(general);
  await saveFacebook(facebook);
  await admin.context().close();
});

test("everything that is filled shows, and a link opens its channel", async ({ page }) => {
  await page.goto("/about");
  await expect(page.getByTestId("pattern-band")).toContainText("مدرّس بمسجد الدفراوي");
  await expect(page.getByRole("heading", { name: "ترجمة الشيخ" })).toBeVisible();
  await expect(page.getByTestId("channels").getByRole("link")).toHaveText([/يوتيوب/, /فيسبوك/, /قناة تليجرام/, /بوت الشيخ الشيمي/]);
  await expect(page.getByTestId("channels").getByRole("link", { name: /فيسبوك/ })).toHaveAttribute("href", seeded.facebook);
  await expect(page.getByTestId("mosque-card")).toContainText("مسجد الدفراوي");
  // The note about questions came back with its page (006).
  await expect(page.getByRole("main").getByRole("link", { name: "اسأل الشيخ" })).toHaveAttribute("href", "/ask");
});

test("a saved text is shown as it was typed, and a part without a value is left out", async ({ page }) => {
  await saveGeneral({ about: "الفقرة <b>الأولى</b>\n\nالفقرة الثانية\nسطر تاني", address: "", map: "", role: "" });
  await saveFacebook("");
  await page.goto("/about");
  const main = page.getByRole("main");
  await expect(main.getByRole("paragraph").filter({ hasText: "الفقرة" })).toHaveText(["الفقرة <b>الأولى</b>", "الفقرة الثانية سطر تاني"]);
  await expect(main.locator("b")).toHaveCount(0);
  await expect(page.getByTestId("channels").getByRole("link")).toHaveCount(3);
  await expect(page.getByRole("link", { name: "فيسبوك" })).toHaveCount(0);
  await expect(page.getByText("مدرّس بمسجد الدفراوي")).toHaveCount(0);
  for (const address of ["/about", "/schedule"]) {
    await page.goto(address);
    await expect(page.getByTestId("mosque-card")).toHaveText("مسجد الدفراوي");
    await expect(page.getByRole("link", { name: "الخريطة" })).toHaveCount(0);
  }
});

test("with empty settings no page has a placeholder, and none has a WhatsApp number", async ({ page }) => {
  test.setTimeout(90_000);
  await saveGeneral({ mosque: "", address: "", map: "", role: "", about: "" });
  // The admin is told what the visitors no longer see.
  await admin.goto("/admin/settings");
  await expect(admin.getByText("فاضي، فمش ظاهر في الموقع لحد ما تكتبه.")).toHaveCount(4);
  await expect(admin.getByText("فاضية، فقسم «ترجمة الشيخ» مش ظاهر في الموقع لحد ما تكتبها.")).toBeVisible();

  await page.goto("/about");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "ترجمة الشيخ" })).toHaveCount(0);
  for (const address of ["/about", "/schedule"]) {
    await page.goto(address);
    await expect(page.getByTestId("mosque-card")).toHaveCount(0);
  }

  for (const { path } of PUBLIC_PAGES) {
    await page.goto(path);
    const said = await page.evaluate(() => {
      const attributes = [...document.querySelectorAll("meta[content], [aria-label], [title], [alt], [placeholder]")].flatMap((element) =>
        ["content", "aria-label", "title", "alt", "placeholder"].map((name) => element.getAttribute(name) ?? ""),
      );
      const data = [...document.querySelectorAll('script[type="application/ld+json"]')].map((script) => script.textContent ?? "");
      return [document.title, document.body.innerText, ...attributes, ...data];
    });
    // Around words: a list in the structured data has brackets too, before a quotation mark or a brace. The seeded answers
    // are such words themselves, because nobody writes words for the sheikh; these alone may stand.
    for (const text of said) expect(text.replaceAll(SEEDED_ANSWER, ""), path).not.toMatch(/\[\s*[؀-ۿ][^\]]*\]/);
    expect(await page.content(), path).not.toMatch(/wa\.me\/\+?\d|whatsapp\.com\/send\?phone|href="tel:/i);
  }
});
