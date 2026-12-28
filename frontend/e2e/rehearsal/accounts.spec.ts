import { expect, test, type Browser, type Page } from "@playwright/test";
import { strings } from "../../src/lib/strings";
import { codeField, fillSignUp, passwordField } from "../accounts";
import { found, pages, readAll, routes, telegram, type Allowed, type Read } from "./everything";
import { PASSWORD, signIn } from "./sign-in";

/**
 * The browser's half of the search over everything (spec 007, T062, SC-005 and SC-010). A student makes an account, listens,
 * connects Telegram, fails and passes an exam, and deletes the account. A second one was an admin for a moment. Then every
 * page and every answer of the API is read for the words of `deploy/test/learners.txt`, as a visitor, as the other one, as the
 * student and as the admin. The part `accounts` of `deploy/test/rehearsal-server.sh` looks through the server.
 */
const STUDENT = { email: process.env.STUDENT_EMAIL!, name: process.env.STUDENT_NAME!, password: process.env.STUDENT_PASSWORD!, chat: process.env.STUDENT_CHAT! };
const FORMER = { email: process.env.FORMER_EMAIL!, name: process.env.FORMER_NAME!, password: process.env.FORMER_PASSWORD! };
const ESSAY = process.env.STUDENT_ESSAY!;
const EXAM = { question: process.env.EXAM_QUESTION!, explanation: process.env.EXAM_EXPLANATION!, note: process.env.EXAM_NOTE! };
const SERIES = "سلسلة اختبار البروفة";

const words = strings.auth;
const mine = strings.account;
const ofMail = (email: string) => email.split("@")[0];
const all = [ofMail(STUDENT.email), STUDENT.name, STUDENT.password, STUDENT.chat, ofMail(FORMER.email), FORMER.name, FORMER.password, ESSAY, ...Object.values(EXAM)];
const phone = async (browser: Browser) => (await browser.newContext({ viewport: { width: 390, height: 844 } })).newPage();

/** The code of the newest email to this address, as the made-up world got it. */
async function codeOf(email: string, notThis?: string): Promise<string> {
  let code: string | undefined;
  await expect(async () => {
    const lines = (await (await fetch("https://mailbox.alshimy.test/")).text()).split("\n").filter(Boolean);
    const mails = lines.map((line) => JSON.parse((JSON.parse(line) as { email: string }).email) as { to: string[]; text: string });
    code = mails.filter(({ to }) => to.includes(email)).at(-1)?.text.match(/\b\d{6}\b/)?.[0];
    expect(code !== undefined && code !== notThis, "a new code has come").toBe(true);
  }).toPass({ timeout: 60_000 });
  return code!;
}

/** The own requests of a page that is signed in. */
async function requestsOf(page: Page) {
  const session = await page.request.get("/api/v1/session");
  expect(session.ok()).toBe(true);
  const { csrf_token } = (await session.json()) as { csrf_token: string };
  const headers = { Origin: "https://alshimy.com", "X-CSRF-Token": csrf_token };
  const ask = (method: string, path: string, data?: unknown, version?: number) =>
    page.request.fetch(`/api/v1${path}`, { method, data, headers: version === undefined ? headers : { ...headers, "If-Match": String(version) } });
  return {
    ask,
    async send<T>(method: string, path: string, data?: unknown, version?: number): Promise<T> {
      const response = await ask(method, path, data, version);
      expect(response.ok(), `${method} ${path}: ${response.status()} ${response.ok() ? "" : await response.text()}`).toBe(true);
      return (response.status() === 204 ? null : await response.json()) as T;
    },
  };
}
type Requests = Awaited<ReturnType<typeof requestsOf>>;
type Versioned = { id: string; version: number };

async function enter(page: Page, { email, password }: { email: string; password: string }) {
  await page.goto("/auth/login");
  await page.getByLabel(words.signup.email).fill(email);
  await passwordField(page).fill(password);
  await page.getByRole("button", { name: words.login.submit, exact: true }).click();
}

/** Makes an account through the pages, after a code that is wrong. */
async function join(page: Page, { email, name, password }: { email: string; name: string; password: string }) {
  await fillSignUp(page, { email, name: `ماجد ${name} سليم`, password });
  const code = await codeOf(email);
  await codeField(page).fill(String((Number(code) + 1) % 1_000_000).padStart(6, "0"));
  await expect(page.locator("main").getByRole("alert").filter({ hasText: /./ })).toBeVisible({ timeout: 20_000 });
  await expect(codeField(page)).toHaveValue("");
  await codeField(page).fill(code);
  // By itself once; after that the button sends.
  await page.getByRole("button", { name: words.code.submit, exact: true }).click();
  await expect(page.getByTestId("auth-done")).toBeVisible({ timeout: 20_000 });
}

/** A finished series with a lesson and an open exam of three questions, two of them with marks for the right answer. */
async function makeExam(admin: Requests): Promise<{ series: string; slug: string; lesson: string; exam: string }> {
  const { data: categories } = await admin.send<{ data: { id: string }[] }>("GET", "/admin/categories");
  const category = categories[0]?.id ?? (await admin.send<{ id: string }>("POST", "/admin/categories", { name: "علم الاختبار" })).id;
  let series = await admin.send<Versioned & { slug: string }>("POST", "/admin/series", { title: SERIES, category_id: category, status: "completed" });
  const lesson = await admin.send<Versioned>("POST", `/admin/series/${series.id}/lessons`, {
    number: 1,
    title: "درس الاختبار",
    recorded_at: "2026-01-01",
    video_source: "youtube",
    youtube_url: "https://www.youtube.com/watch?v=abcdefghijk",
  });
  await admin.send("POST", `/admin/items/${lesson.id}/state`, { state: "published" }, lesson.version);
  series = await admin.send("GET", `/admin/series/${series.id}`);
  await admin.send("POST", `/admin/series/${series.id}/state`, { state: "published" }, series.version);

  const path = `/admin/series/${series.id}/exam`;
  let exam = await admin.send<Versioned>("POST", path);
  const change = async (method: string, action: string, body: unknown) => {
    exam = await admin.send<Versioned>(method, `/admin/exams/${exam.id}${action}`, body, exam.version);
  };
  await change("PATCH", "", { duration_min: 20, max_attempts: 2, reveal: "final" });
  const [first, right, second, third] = Array.from({ length: 4 }, () => crypto.randomUUID());
  const text = (number: number) => `سؤال تجريبي ${number} ${EXAM.question}`;
  const options = [{ id: right, text: "اختيار 1" }, { id: crypto.randomUUID(), text: "اختيار 2" }];
  await change("PUT", `/questions/${first}`, { id: first, kind: "choice", text: text(1), options, right, explanation: EXAM.explanation });
  await change("PUT", `/questions/${second}`, { id: second, kind: "true_false", text: text(2), right: "true", explanation: EXAM.explanation });
  await change("PUT", `/questions/${third}`, { id: third, kind: "essay", text: text(3), points: 3, max_length: 500, notes: EXAM.note });
  await change("POST", "/publication", { as: null });
  return { series: series.id, slug: series.slug, lesson: lesson.id, exam: exam.id };
}

type Sheet = { holder: string; questions: { id: string; kind: string; options?: { id: string; text: string }[] }[] };

/** One attempt. `right` false answers what the server counts wrongly. */
async function takeExam(student: Requests, slug: string, right: boolean): Promise<string> {
  const { id } = await student.send<{ id: string }>("POST", "/me/attempts", { series: slug });
  const paper = await student.send<Sheet>("POST", `/me/attempts/${id}/holder`, { after: null, as: null });
  const answers = paper.questions.map((question) =>
    question.kind === "essay"
      ? { question: question.id, essay: `إجابة تجريبية ${ESSAY}` }
      : { question: question.id, choice: question.kind === "choice" ? question.options!.find(({ text }) => text === `اختيار ${right ? 1 : 2}`)!.id : String(right) },
  );
  await student.send("PUT", `/me/attempts/${id}/answers`, { holder: paper.holder, seq: 1, answers });
  // An answer to what is not a question, and a holder that is not one.
  expect((await student.ask("PUT", `/me/attempts/${id}/answers`, { holder: paper.holder, seq: 2, answers: [{ question: crypto.randomUUID(), essay: ESSAY }] })).ok()).toBe(false);
  expect((await student.ask("PUT", `/me/attempts/${id}/answers`, { holder: crypto.randomUUID(), seq: 2, answers })).ok()).toBe(false);
  return id;
}

type Whole = Versioned & { auto: { points: number }; questions: { question: { id: string; kind: string } }[] };

async function grade(admin: Requests, attempt: string, points: number): Promise<void> {
  let whole = await admin.send<Whole>("GET", `/admin/attempts/${attempt}`);
  const essay = whole.questions.find(({ question }) => question.kind === "essay")!.question.id;
  whole = await admin.send("PUT", `/admin/attempts/${attempt}/scores`, { question: essay, points, comment: "تعليق تجريبي" }, whole.version);
  await admin.send("POST", `/admin/attempts/${attempt}/release`, { total: whole.auto.points + points }, whole.version);
}

const resultsIn = async () => (await telegram({ do: "messages", chat: Number(STUDENT.chat) })).filter(({ button_url }) => button_url?.endsWith("/me")).length;

const nobody = "00000000-0000-4000-8000-000000000000";

/** What there is to read, with this exam, these attempts and this student as the examples. */
async function addresses(admin: Requests, slug: string, exam: { series: string; lesson: string; exam: string }, attempts: string[], student: string) {
  const at = encodeURIComponent(slug);
  const some = (path: string, ids: string[]) => ids.map((id) => `${path}/${id}`);
  const states = ["all", "running", "waiting", "passed", "failed"].map((state) => `state=${state}`);
  const search = [SERIES, STUDENT.name, ESSAY, EXAM.question].map((text) => `?q=${encodeURIComponent(text)}`);
  const allPages = pages({
    "/ask/track/[token]": [`/ask/track/${"x".repeat(43)}`],
    "/qa/[address]": ["/qa/1"],
    "/search": ["/search", `/search?q=${encodeURIComponent(SERIES)}`],
    "/series/[slug]": [`/series/${at}`],
    "/series/[slug]/[number]": [`/series/${at}/1`],
    "/lectures/[slug]": ["/lectures/none"],
    "/category/[slug]": ["/category/none"],
    "/exams/[slug]": [`/exams/${at}`],
    "/me/attempts/[id]": some("/me/attempts", attempts),
    "/admin/settings": ["/admin/settings", "/admin/settings?tab=students"],
    "/admin/students/[id]": some("/admin/students", [student]),
    "/admin/questions/[id]": [`/admin/questions/${nobody}`],
    "/admin/items/[id]": [`/admin/items/${exam.lesson}`],
    "/admin/series/[id]": [`/admin/series/${exam.series}`],
    "/admin/series/[id]/bulk-audio": [`/admin/series/${exam.series}/bulk-audio`],
    "/admin/exams/[series]": [`/admin/exams/${exam.series}`, ...states.map((state) => `/admin/exams/${exam.series}?tab=attempts&${state}`)],
    "/admin/grading/[id]": some("/admin/grading", attempts),
  });
  const v1 = (list: string[]) => list.map((one) => `/api/v1${one}`);
  const allRoutes = routes({
    "/api/v1/public-questions/:number": v1(["/public-questions/1"]),
    "/api/v1/public-questions/search": v1(search.map((q) => `/public-questions/search${q}`)),
    "/api/v1/search": v1(search.map((q) => `/search${q}`)),
    "/api/v1/admin/questions/:id": v1([`/admin/questions/${nobody}`]),
    "/api/v1/admin/questions/:id/voice": v1([`/admin/questions/${nobody}/voice`]),
    "/api/v1/admin/uploads/multipart/requests/:requestID": v1([`/admin/uploads/multipart/requests/${nobody}`]),
    "/api/v1/admin/uploads/:id": v1([`/admin/uploads/${nobody}`]),
    "/api/v1/admin/uploads/:id/multipart": v1([`/admin/uploads/${nobody}/multipart`]),
    "/api/v1/admin/uploads/:id/multipart/verification": v1([`/admin/uploads/${nobody}/multipart/verification`]),
    "/api/v1/admin/series/:id": v1([`/admin/series/${exam.series}`]),
    "/api/v1/admin/series/:id/exam": v1([`/admin/series/${exam.series}/exam`]),
    "/api/v1/admin/items/:id": v1([`/admin/items/${exam.lesson}`]),
    "/api/v1/admin/exams/:id/attempts": v1([`/admin/exams/${exam.exam}/attempts`]),
    "/api/v1/admin/exams/:id/attempts/file": v1([`/admin/exams/${exam.exam}/attempts/file`]),
    "/api/v1/admin/attempts/:id": v1(some("/admin/attempts", attempts)),
    "/api/v1/admin/students/:id": v1([`/admin/students/${student}`]),
    "/api/v1/categories/:slug": v1(["/categories/none"]),
    "/api/v1/exams/:slug": v1([`/exams/${at}`]),
    "/api/v1/me/exams/:slug": v1([`/me/exams/${at}`]),
    "/api/v1/me/attempts/:id": v1(some("/me/attempts", attempts)),
    "/api/v1/lectures/:slug": v1(["/lectures/none"]),
    "/api/v1/series/:slug": v1([`/series/${at}`]),
    "/api/v1/series/:slug/lessons": v1([`/series/${at}/lessons`]),
    "/api/v1/series/:slug/index": v1([`/series/${at}/index`]),
    "/api/v1/series/:slug/lessons/:number": v1([`/series/${at}/lessons/1`]),
    "/api/v1/items/:id/playback": v1([`/items/${exam.lesson}/playback`]),
  });
  const ofAdmins = (address: string) => /^(\/api\/v1)?\/admin(\/|$)/.test(address);
  const everything = [...allPages, ...allRoutes, "/sitemap.xml", "/robots.txt"];
  return { forAdmins: everything.filter(ofAdmins), forAll: everything.filter((address) => !ofAdmins(address)) };
}

/** The search of the site says first what it was asked for. Only what it found is looked through. */
function withoutQueries(read: Read[]): Read[] {
  return read.map((one) => {
    if (!one.address.startsWith("/api/v1/search?") || one.status !== 200) return one;
    const { query, ...rest } = JSON.parse(one.text);
    expect(one.address).toBe(`/api/v1/search?q=${encodeURIComponent(query)}`);
    return { ...one, text: JSON.stringify(rest) };
  });
}

const answered = (read: Read[]) => read.filter(({ status }) => status === 429 || status >= 500).map(({ status, address }) => `${status} ${address}`);

/** What the admins read, and why. The password and the chat are in no answer to anybody. */
const forAdmins = (who: { name: string; email: string }): Allowed[] => [
  { place: /^(\/api\/v1)?\/admin\/students\//, words: [who.name, ofMail(who.email)], because: "an admin looks after the students (FR-044)" },
  { place: /\/admin\/exams\/[^/]+\/attempts\/file$/, words: [who.name, ofMail(who.email)], because: "the file of the results has both (Q8)" },
  { place: /\/admin\/(grading|attempts)|\/admin\/exams\/[^/]+(\?tab=attempts|\/attempts)/, words: [who.name], because: "whoever grades sees whose it is" },
  { place: /\/admin\/(grading|attempts)\//, words: [ESSAY, ...Object.values(EXAM)], because: "whoever grades sees the answer, the question and what is right" },
  { place: /\/admin\/(exams\/[^/]+|series\/[^/]+\/exam)$/, words: Object.values(EXAM), because: "whoever writes the exam" },
];

test("accounts: a student learns and is examined, and only the student and the admins read it", async ({ page, browser }) => {
  test.setTimeout(900_000);
  await signIn(page, PASSWORD);
  await expect(page).toHaveURL(/\/admin/, { timeout: 40_000 });
  const admin = await requestsOf(page);
  const exam = await makeExam(admin);

  const phoneOne = await phone(browser);
  await enter(phoneOne, STUDENT);
  await expect(phoneOne.locator("main").getByRole("alert").filter({ hasText: /./ })).toBeVisible({ timeout: 40_000 });
  await join(phoneOne, STUDENT);
  const student = await requestsOf(phoneOne);
  await student.send("POST", "/me/listening", { changes: [{ item: exam.lesson, sound: { sec: 30, duration: 60, ago: 1 }, film: null, heard: { value: true, ago: 1 } }] });
  expect((await student.send<{ data: unknown[] }>("GET", "/me/listening")).data).toHaveLength(1);
  expect((await student.ask("PATCH", "/me", { name: STUDENT.name })).status()).toBe(422);
  expect((await student.ask("POST", "/session-confirmations", { password: `${STUDENT.password}-wrong` })).status()).toBe(401);
  const link = await student.send<{ url: string }>("POST", "/me/telegram");
  await telegram({ do: "press_start", chat: Number(STUDENT.chat), payload: new URL(link.url).searchParams.get("start") });
  await expect.poll(async () => (await student.send<{ telegram: { linked: boolean } }>("GET", "/me")).telegram.linked, { timeout: 30_000 }).toBe(true);

  // The other one is on the list of admins for a while, and is a student again.
  const phoneTwo = await phone(browser);
  await join(phoneTwo, FORMER);
  await admin.send("POST", "/admin/admins", { email: FORMER.email });
  await phoneTwo.goto("/auth/reset");
  await phoneTwo.getByLabel(words.signup.email).fill(FORMER.email);
  const before = await codeOf(FORMER.email);
  await phoneTwo.getByRole("button", { name: words.recover.send }).click();
  await expect(codeField(phoneTwo)).toBeVisible({ timeout: 40_000 });
  await codeField(phoneTwo).fill(await codeOf(FORMER.email, before));
  await phoneTwo.getByLabel(words.recover.next, { exact: true }).fill(FORMER.password);
  await phoneTwo.getByLabel(words.recover.repeat).fill(FORMER.password);
  await phoneTwo.getByRole("button", { name: words.recover.save }).click();
  await expect(phoneTwo.getByTestId("auth-done")).toBeVisible({ timeout: 20_000 });
  await expect.poll(async () => JSON.stringify((await admin.send<{ data: { email: string; status: string }[] }>("GET", "/admin/admins")).data.filter(({ email }) => email === FORMER.email).map(({ status }) => status))).toBe('["active"]');
  await admin.send("DELETE", `/admin/admins/${encodeURIComponent(FORMER.email)}`);
  await phoneTwo.context().clearCookies();
  await enter(phoneTwo, FORMER);
  await phoneTwo.waitForURL((url) => !url.pathname.startsWith("/auth/"), { timeout: 40_000 });

  // Failed: the student may try again, so nobody says yet what was right.
  const attempts = [await takeExam(student, exam.slug, false)];
  const { data: list } = await admin.send<{ data: { id: string }[] }>("POST", "/admin/students/search", { q: STUDENT.name, state: null, page: 1 });
  expect(list).toHaveLength(1);
  const where = await addresses(admin, exam.slug, exam, attempts, list[0].id);
  const look = (read: Read[], allowed: Allowed[]) => found(withoutQueries(read), all, allowed);
  const own = (person: { name: string; email: string }): Allowed => ({ place: /^(\/api\/v1)?\/(me|session)$/, words: [person.name, ofMail(person.email)], because: "the own account" });
  const paper: Allowed = { place: /\/me\/attempts\//, words: [EXAM.question, ESSAY], because: "the own attempt" };
  const ofMe = where.forAll.filter((address) => /\/(me|exams|session|sessions)(\/|$)/.test(address));

  const while_running = await readAll(phoneOne.request, ofMe);
  expect(answered(while_running)).toEqual([]);
  expect(look(while_running, [own(STUDENT), paper])).toEqual([]);
  const first = await student.send<Sheet>("POST", `/me/attempts/${attempts[0]}/holder`, { after: null, as: null });
  expect(look([{ address: "/me/attempts/holder", status: 200, text: JSON.stringify(first) }], [paper])).toEqual([]);
  await student.send("POST", `/me/attempts/${attempts[0]}/submission`, { holder: first.holder, seq: 3, answers: [] });
  await grade(admin, attempts[0], 1);
  await expect.poll(resultsIn, { timeout: 60_000 }).toBe(1);

  const visitor = await phone(browser);
  const asVisitor = await readAll(visitor.request, where.forAll);
  const asOther = await readAll(phoneTwo.request, where.forAll);
  const asStudent = await readAll(phoneOne.request, ofMe);
  expect([...answered(asVisitor), ...answered(asOther), ...answered(asStudent)]).toEqual([]);
  expect(look(asVisitor, [])).toEqual([]);
  expect(look(asOther, [own(FORMER)])).toEqual([]);
  expect(look(asStudent, [own(STUDENT), paper])).toEqual([]);
  // What was read was the real thing.
  const text = (read: Read[], address: string) => read.find((one) => one.address === address)!;
  expect(text(asVisitor, `/api/v1/exams/${encodeURIComponent(exam.slug)}`).text).toContain('"questions":3');
  expect(text(asOther, "/api/v1/me").text).toContain(FORMER.name);
  expect(text(asOther, `/api/v1/me/attempts/${attempts[0]}`).status).toBe(404);
  expect(text(asStudent, `/api/v1/me/attempts/${attempts[0]}`).text).toContain('"review_after":"pass_or_last"');

  // Passed: now the student reads what was right. The note for whoever grades stays with them.
  attempts.push(await takeExam(student, exam.slug, true));
  const second = await student.send<Sheet>("POST", `/me/attempts/${attempts[1]}/holder`, { after: null, as: null });
  await student.send("POST", `/me/attempts/${attempts[1]}/submission`, { holder: second.holder, seq: 3, answers: [] });
  await grade(admin, attempts[1], 3);
  await expect.poll(resultsIn, { timeout: 60_000 }).toBe(2);
  const now = await addresses(admin, exam.slug, exam, attempts, list[0].id);
  const passed = await readAll(phoneOne.request, now.forAll);
  const after = await readAll(phoneTwo.request, now.forAll);
  expect([...answered(passed), ...answered(after)]).toEqual([]);
  expect(look(passed, [own(STUDENT), paper, { place: /\/me\/attempts\//, words: [EXAM.explanation], because: "the exam is passed" }])).toEqual([]);
  expect(look(after, [own(FORMER)])).toEqual([]);
  expect(text(passed, `/api/v1/me/attempts/${attempts[1]}`).text).toContain(EXAM.explanation);

  const asAdmin = await readAll(page.request, now.forAdmins);
  expect(answered(asAdmin)).toEqual([]);
  expect(look(asAdmin, forAdmins(STUDENT))).toEqual([]);
  expect(text(asAdmin, `/api/v1/admin/attempts/${attempts[1]}`).text).toContain(EXAM.note);
  expect(text(asAdmin, `/api/v1/admin/exams/${exam.exam}/attempts/file`).text).toContain(STUDENT.email);
});

test("accounts-end: a deleted account is in no page and no answer", async ({ page, browser }) => {
  test.setTimeout(600_000);
  await signIn(page, PASSWORD);
  await expect(page).toHaveURL(/\/admin/, { timeout: 40_000 });
  const admin = await requestsOf(page);
  const { data: rows } = await admin.send<{ data: { series: { id: string; title: string }; exam: { id: string } | null }[] }>("GET", "/admin/exams");
  const [{ series, exam }] = rows.filter((row) => row.series.title === SERIES);
  // `/admin/items` has only what belongs to no series.
  const { slug, lessons } = await admin.send<{ slug: string; lessons: { id: string }[] }>("GET", `/admin/series/${series.id}`);
  expect(lessons).toHaveLength(1);
  const { data: attempts } = await admin.send<{ data: { id: string; student: { id: string } }[] }>("GET", `/admin/exams/${exam!.id}/attempts`);
  expect(attempts).toHaveLength(2);

  const leave = async (who: { email: string; password: string }) => {
    const own = await phone(browser);
    await enter(own, who);
    await own.waitForURL((url) => !url.pathname.startsWith("/auth/"), { timeout: 40_000 });
    await own.goto("/me");
    await own.getByRole("button", { name: mine.remove.open }).click();
    const window = own.getByTestId("delete-account");
    await window.getByLabel(mine.remove.password).fill(who.password);
    await window.getByRole("button", { name: mine.remove.confirm }).click();
    await expect(own.getByText(mine.remove.done)).toBeVisible({ timeout: 20_000 });
    return own;
  };
  const phoneOne = await leave(STUDENT);
  const where = await addresses(admin, slug, { series: series.id, lesson: lessons[0].id, exam: exam!.id }, attempts.map(({ id }) => id), attempts[0].student.id);
  const gone = [ofMail(STUDENT.email), STUDENT.name, STUDENT.password, STUDENT.chat, ESSAY];
  const read = withoutQueries([...(await readAll(phoneOne.request, where.forAll)), ...(await readAll(page.request, where.forAdmins))]);
  const { data: list } = await admin.send<{ data: unknown[] }>("POST", "/admin/students/search", { q: STUDENT.name, state: null, page: 1 });
  expect(list).toEqual([]);
  expect(answered(read)).toEqual([]);
  expect(found(read, gone, [])).toEqual([]);
  expect(read.find(({ address }) => address === `/api/v1/admin/attempts/${attempts[0].id}`)!.status).toBe(404);

  await leave(FORMER);
});
