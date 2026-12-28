import { randomUUID } from "crypto";
import { execFileSync } from "child_process";
import fs from "fs";
import { expect, request, type Page } from "@playwright/test";
import { e2eDatabaseEnvironment, RUN_STATE_FILE_PATH, SEED_BINARY_PATH } from "../src/lib/api/e2e-infrastructure";
import { frontendOrigin } from "../src/lib/api/e2e-ports";
import type { NewQuestion, Receipt } from "../src/lib/api/questions";
import { DUMMY_TOKEN } from "./test";

/** What an admin, the worker and the bot do to a question; `questionStates` of `backend/cmd/e2e-seed`. */
export type QuestionState = "drafted" | "begun" | "linked" | "answered" | "corrected" | "undelivered" | "closed" | "deleted";

/**
 * Asks as a visitor does, without the screen: a spec of the panel needs questions, and the form has its own spec. One
 * address can ask twice a day and one network twenty times, here too.
 */
export async function askAs(email: string, body: string, further: Partial<NewQuestion> = {}): Promise<Receipt> {
  const visitor = await request.newContext({ baseURL: frontendOrigin(), extraHTTPHeaders: { Origin: frontendOrigin() } });
  try {
    const bootstrap = await visitor.get("/api/v1/session/bootstrap");
    const { csrf_token: csrf } = await bootstrap.json();
    // A cookie for https only, which this client keeps to itself on the test's http.
    const cookie = bootstrap.headersArray().filter(({ name }) => name.toLowerCase() === "set-cookie").map(({ value }) => value.split(";")[0]).join("; ");
    const question: NewQuestion = { request_id: randomUUID(), email, name: null, category_id: null, body, channel: "email", ...further };
    const response = await visitor.post("/api/v1/questions", { data: question, headers: { Cookie: cookie, "X-CSRF-Token": csrf, "X-Human-Check": DUMMY_TOKEN } });
    if (!response.ok()) throw new Error(`Asking: ${response.status()} ${await response.text()}`);
    return (await response.json()) as Receipt;
  } finally {
    await visitor.dispose();
  }
}

/** Asks through the form, and gives the number of the question. The page is then the private one. */
export async function askOnPage(page: Page, question: { email: string; name: string; body: string; byTelegram?: boolean }): Promise<string> {
  await page.goto("/ask");
  await page.getByRole("textbox", { name: "البريد الإلكتروني" }).fill(question.email);
  await page.getByRole("textbox", { name: "الاسم" }).fill(question.name);
  await page.getByRole("textbox", { name: "سؤالك" }).fill(question.body);
  if (question.byTelegram) await page.getByRole("radio", { name: "تليجرام" }).check();
  await page.getByRole("button", { name: "إرسال السؤال" }).click();
  await page.waitForURL(/\/ask\/track\/[\w-]{43}/);
  const code = page.getByText(/^Q-[0-9A-Z]{5}$/).first();
  await expect(code).toBeVisible();
  return code.innerText();
}

/** Brings a question into the next state, as the asker's page finds it then. */
export function moveQuestion(code: string, state: QuestionState): void {
  const { dbName } = JSON.parse(fs.readFileSync(RUN_STATE_FILE_PATH, "utf-8"));
  execFileSync(SEED_BINARY_PATH, ["-move-question", code, "-to", state], { env: { ...process.env, ...e2eDatabaseEnvironment(dbName) }, stdio: "pipe" });
}
