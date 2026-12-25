import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { expect, test } from "./test";

/**
 * D-100 — the password floor, the reveal control, and the accepted reset request.
 *
 * Three reported defects, all of them things a unit test can only half prove:
 *
 *   1. the product asked for fifteen characters where eight is the policy,
 *   2. the reveal control sat on top of the value on an RTL page, and
 *   3. an accepted reset request left the address and a live Send button on screen, so a finished
 *      step looked unfinished and was pressed again. Since 007 the step with the code takes its place.
 *
 * The first is asserted here only at the boundary the reader meets — the refusal a form shows —
 * because the agreement between the two layers is proved in
 * `src/components/auth/password-policy-and-recovery.test.ts`, which reads the Go constant directly.
 */

const RESET_ENDPOINT = "**/api/v1/password-reset-requests";

/* --------------------------------------------------------- the reveal control */

test.describe("the password reveal control", () => {
  test("does not sit on top of the value", async ({ page }) => {
    await page.goto("/auth/signup");

    const field = page.locator("#password");
    await expect(field).toBeVisible();
    // Long enough to reach the edge of the field in either direction.
    await field.fill("passphrase-that-runs-the-width-of-the-field");

    const control = page.getByRole("button", { name: "إظهار كلمة السر" });
    await expect(control).toBeVisible();

    const box = (await field.boundingBox())!;
    const button = (await control.boundingBox())!;

    // The control is inside the field's box, at one of its inline edges.
    expect(button.x).toBeGreaterThanOrEqual(box.x - 1);
    expect(button.x + button.width).toBeLessThanOrEqual(box.x + box.width + 1);

    // The page reads right to left, so the trailing edge — where the control belongs — is the left.
    const controlOnTheLeft = button.x < box.x + box.width / 2;
    expect(controlOnTheLeft, "the reveal control is not on the trailing edge").toBe(true);

    // And the field reserves that space, so the value cannot run underneath it. The reserved side
    // is read from the computed padding rather than assumed, which is the whole defect.
    const paddingLeft = await field.evaluate((element) =>
      parseFloat(window.getComputedStyle(element).paddingLeft),
    );
    expect(paddingLeft, "the field reserves no room on the side the reveal control is on").toBeGreaterThanOrEqual(
      button.width - 1,
    );
  });

  test("is masked by default, reachable by keyboard, and says which state it is in", async ({
    page,
  }) => {
    await page.goto("/auth/signup");

    const field = page.locator("#password");
    await field.fill("a-real-passphrase");
    await expect(field).toHaveAttribute("type", "password");

    const control = page.getByRole("button", { name: "إظهار كلمة السر" });
    await expect(control).toHaveAttribute("aria-pressed", "false");

    const before = (await field.boundingBox())!;
    await control.focus();
    await expect(control).toBeFocused();
    await page.keyboard.press("Enter");

    await expect(field).toHaveAttribute("type", "text");
    const revealed = page.getByRole("button", { name: "إخفاء كلمة السر" });
    await expect(revealed).toHaveAttribute("aria-pressed", "true");

    // Nothing moves when it is toggled.
    const after = (await field.boundingBox())!;
    expect(Math.abs(after.x - before.x)).toBeLessThanOrEqual(1);
    expect(Math.abs(after.width - before.width)).toBeLessThanOrEqual(1);

    await page.keyboard.press("Enter");
    await expect(field).toHaveAttribute("type", "password");
  });
});

/* ------------------------------------------------------------ the eight-character floor */

test.describe("the password policy the reader meets", () => {
  test("eight characters are accepted where seven are refused", async ({ page }) => {
    await page.goto("/auth/signup");

    await expect(page.locator("#password-hint")).toContainText("8");
    await expect(page.locator("#password-hint")).not.toContainText("15");

    await page.locator("#full-name").fill("أحمد علي حسن");
    await page.locator("#email").fill("reader@example.test");

    await page.locator("#password").fill("frt9xqz");
    await page.getByRole("button", { name: "إنشاء الحساب" }).click();
    await expect(page.locator("#password-error")).toContainText("8");

    await page.locator("#password").fill("frt9xqzm");
    // Eight characters clear the client rule: whatever the form complains about next, it is not
    // the password.
    await page.getByRole("button", { name: "إنشاء الحساب" }).click();
    await expect(page.locator("#password-error")).toHaveCount(0);
  });
});

/* ------------------------------------------------------- an address that is refused (BR-A7) */

const notRight = "الإيميل ده مش مكتوب صح.";
const noEmail = "اكتب إيميلك.";

test("signing up with a letter outside English is refused on the email field, and nothing is sent", async ({ page }) => {
  const sent: string[] = [];
  page.on("request", (request) => {
    if (request.url().includes("/student-registrations")) sent.push(request.url());
  });
  await page.goto("/auth/signup");
  await page.locator("#full-name").fill("أحمد علي حسن");
  await page.locator("#password").fill("a long enough passphrase 42");
  // The dotted I is in the domain and the Kelvin sign before the @: a browser treats the two apart.
  for (const address of ["admin@masj\u0130d.example", "mar\u212A@masjid.example"]) {
    await page.locator("#email").fill(address);
    await page.getByRole("button", { name: "إنشاء الحساب" }).click();
    await expect(page.locator("#email-error")).toHaveText(notRight);
    await expect(page.locator("#email")).toBeFocused();
    await page.locator("#email").fill("");
    await page.getByRole("button", { name: "إنشاء الحساب" }).click();
    await expect(page.locator("#email-error")).toHaveText(noEmail);
  }
  expect(sent).toEqual([]);

  // Only the server knows what the email sender accepts.
  await page.locator("#email").fill("<reader@example.test>");
  await page.getByRole("button", { name: "إنشاء الحساب" }).click();
  await expect(page.locator("#email-error")).toHaveText(notRight);
  await expect(page.locator("#email")).toBeFocused();
});

test("asking for a new password says why an address is refused, and takes one pasted with direction marks", async ({ page }) => {
  await page.goto("/auth/reset");
  const email = page.locator("#email");
  const send = page.getByRole("button", { name: "ابعت الكود" });
  for (const [address, message] of [
    ["", noEmail],
    ["admin@masj\u0130d.example", notRight],
    ["rea\u200Fder@example.test", notRight],
    ["reader", notRight],
    ["reader@example.test.", notRight],
  ]) {
    await email.fill(address);
    await send.click();
    await expect(page.locator("#email-error")).toHaveText(message);
    await expect(email).toBeFocused();
  }
  await email.fill("\u200Freader@example.test\u200E");
  await send.click();
  await expect(page.getByTestId("code-step")).toBeVisible();
});

/* ------------------------------------------------------- the accepted reset request */

/** What the server says to every address alike. The minute until the next code is over already. */
const ACCEPTED = {
  code: "PASSWORD_RESET_REQUEST_ACCEPTED",
  verification: {
    challenge_id: "3f1d0a86-6f4a-4a1f-9d0b-2f3a4b5c6d7e",
    masked_email: "so***@e***.test",
    expires_at: "2100-01-01T00:10:00Z",
    resend_available_at: "2026-01-01T00:00:00Z",
    code_length: 6,
    maximum_attempts: 3,
  },
};
const RESEND_ENDPOINT = "**/api/v1/email-verification-code-resends";
const step = (page: Page) => page.getByTestId("code-step");
const ask = async (page: Page, email = "someone@example.test") => {
  await page.goto("/auth/reset");
  await page.locator("#email").fill(email);
  await page.getByRole("button", { name: "ابعت الكود" }).click();
};

test.describe("asking for a new password", () => {
  test("an accepted request replaces the form", async ({ page }) => {
    let requests = 0;
    await page.route(RESET_ENDPOINT, async (route) => {
      requests += 1;
      await route.fulfill({ status: 202, json: ACCEPTED });
    });
    await ask(page);
    await expect(step(page)).toBeVisible();
    expect(requests).toBe(1);

    // The email field and the first button are gone, not merely annotated.
    await expect(page.locator("#email")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "ابعت الكود" })).toHaveCount(0);

    // What is left is the code, another one, another address, and the way back.
    await expect(page.locator("#code")).toBeVisible();
    await expect(page.getByRole("button", { name: "ابعت كود جديد" })).toBeVisible();
    await expect(page.getByRole("button", { name: "غيّر الإيميل" })).toBeVisible();
    await expect(page.getByRole("link", { name: "رجوع لتسجيل الدخول" })).toBeVisible();

    // Nothing on it asserts that an account exists.
    const text = await page.locator("#main").innerText();
    expect(text).not.toContain("someone@example.test");
    expect(text).not.toContain("حسابك");
  });

  test("the same words are shown whether or not the address has an account", async ({ browser }) => {
    const readings: string[] = [];
    for (const email of ["known@example.test", "unknown@example.test"]) {
      const context = await browser.newContext();
      const page = await context.newPage();
      await page.route(RESET_ENDPOINT, (route) => route.fulfill({ status: 202, json: ACCEPTED }));
      await ask(page, email);
      await expect(step(page)).toBeVisible();
      readings.push(await step(page).innerText());
      await context.close();
    }
    expect(readings[0]).toBe(readings[1]);
  });

  test("a server error keeps the form and does not claim the request was taken", async ({ page }) => {
    await page.route(RESET_ENDPOINT, (route) =>
      route.fulfill({
        status: 503,
        contentType: "application/problem+json",
        json: { type: "about:blank", title: "Unavailable", status: 503 },
      }),
    );
    await ask(page);
    await expect(page.locator("form").getByRole("alert").first()).toBeVisible();
    await expect(step(page)).toHaveCount(0);
    // The address the reader typed is still there to retry with.
    await expect(page.locator("#email")).toHaveValue("someone@example.test");
    await expect(page.getByRole("button", { name: "ابعت الكود" })).toBeEnabled();
  });

  test("a refused second code never withdraws the step", async ({ page }) => {
    await page.route(RESET_ENDPOINT, (route) => route.fulfill({ status: 202, json: ACCEPTED }));
    let again = 0;
    await page.route(RESEND_ENDPOINT, async (route) => {
      again += 1;
      expect(route.request().postDataJSON()).toEqual({ challenge_id: ACCEPTED.verification.challenge_id });
      await route.fulfill({
        status: 429,
        contentType: "application/problem+json",
        json: { type: "about:blank", title: "Too many", status: 429, code: again === 1 ? "RATE_LIMITED" : "CODE_LIMIT_REACHED" },
      });
    });
    await ask(page);
    for (const sentence of ["محاولات كثيرة", "طلبت أكواد كتير النهارده. جرّب بكرة."]) {
      await page.getByRole("button", { name: "ابعت كود جديد" }).click();
      await expect(step(page).getByRole("alert")).toContainText(sentence);
      // The first code is still good, so the step stands.
      await expect(page.locator("#code")).toBeEnabled();
      await expect(page.locator("#email")).toHaveCount(0);
    }
    expect(again).toBe(2);
  });

  test("a form that is over starts from the beginning, with its address", async ({ page }) => {
    await page.route(RESET_ENDPOINT, (route) => route.fulfill({ status: 202, json: ACCEPTED }));
    await page.route(RESEND_ENDPOINT, (route) =>
      route.fulfill({
        status: 410,
        contentType: "application/problem+json",
        json: { type: "about:blank", title: "Over", status: 410, code: "CODE_REQUEST_OVER" },
      }),
    );
    await ask(page);
    await page.getByRole("button", { name: "ابعت كود جديد" }).click();
    await expect(page.locator("form").getByRole("alert").filter({ hasText: "الكود خلص وقته. ابدأ من الأول." })).toBeVisible();
    await expect(page.locator("#email")).toHaveValue("someone@example.test");
    expect(await page.evaluate(() => sessionStorage.length)).toBe(0);
  });

  test("the step with the code has no axe violations", async ({ page }) => {
    await page.route(RESET_ENDPOINT, (route) => route.fulfill({ status: 202, json: ACCEPTED }));
    await ask(page);
    await expect(step(page)).toBeVisible();

    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
      .analyze();
    expect(
      results.violations.map((violation) => violation.id),
      JSON.stringify(results.violations, null, 2),
    ).toEqual([]);
  });

  for (const width of [1440, 390]) {
    test(`the step with the code fits ${width}px`, async ({ page }) => {
      await page.setViewportSize({ width, height: 844 });
      await page.route(RESET_ENDPOINT, (route) => route.fulfill({ status: 202, json: ACCEPTED }));
      await ask(page);
      await expect(step(page)).toBeVisible();

      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      );
      expect(overflow).toBeLessThanOrEqual(1);
    });
  }
});
