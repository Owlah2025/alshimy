// exam-day.mjs — 200 students in one exam (spec 007, SC-011). The part exam-day of rehearsal-server.sh runs it twice.
//
//   node exam-day.mjs people              writes who they are to $DAY/people.json, and the SQL that lets them in to stdout
//   node exam-day.mjs one|own             the day itself: all behind one address, or each behind an address of its own
//
// Each student does what a browser does: five pages in the busiest minute, each with who is signed in and what that page
// reads, then the start, the paper, answers with the pauses of the page, and the end in the same moment. Half of them hand
// it in. The others are gone, as with a phone without power, and $DAY/ended says when. What a browser keeps (scripts,
// fonts) is not asked for.
import { createHash, createHmac, randomBytes, randomUUID } from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import https from "node:https";

const [mode] = process.argv.slice(2);
const { DAY, SLUG, ORIGIN = "https://alshimy.com", ONE = ORIGIN, OWN = "https://phones.alshimy.test" } = process.env;
const STUDENTS = 200;
const [MINUTE, ANSWERING] = [60_000, 45_000];
/** 95 of 100 in milliseconds: an answer (SC-011), and what the public pages read (spec 003, SC-007). */
const LIMIT = 300;

if (mode === "people") people();
else await day();

/** As session.go makes a credential, so that nothing here signs in 401 times. */
function people() {
  const digest = (text) => createHash("sha256").update(text).digest("base64").replace(/=+$/, "");
  const session = (account) => {
    const [id, credential] = [randomUUID(), randomBytes(32).toString("base64url")];
    const generation = Buffer.alloc(8);
    generation.writeBigUInt64BE(1n);
    const csrf = createHmac("sha256", process.env.SESSION_CSRF_KEY)
      .update("alshimy-session-csrf-v1").update(Buffer.from([0])).update(id).update(generation).update(digest(credential)).digest("base64url");
    console.log(`INSERT INTO sessions (id, account_id, admitted_epoch, idle_expires_at, absolute_expires_at)
      SELECT '${id}', id, session_epoch, now() + interval '2 hours', now() + interval '3 hours' FROM accounts WHERE ${account};
      INSERT INTO session_credentials (session_id, generation, credential_digest, csrf_digest) VALUES ('${id}', 1, '${digest(credential)}', '${digest(csrf)}');`);
    return { cookie: `__Host-alshimy_session=${credential}`, csrf };
  };
  const students = Array.from({ length: 2 * STUDENTS }, (_, i) => {
    const email = `exam-day-${i}@example.com`;
    console.log(`INSERT INTO accounts (normalized_email, email, role, status, display_name, email_verified_at)
      VALUES ('${email}', '${email}', 'STUDENT', 'ACTIVE', 'طالب تجريبي سليم', now());
      INSERT INTO password_credentials (account_id, password_hash) SELECT id, '$argon2id$nobody-signs-in-with-this' FROM accounts WHERE email = '${email}';`);
    return session(`email = '${email}'`);
  });
  const admin = session("id = (SELECT id FROM accounts WHERE role = 'ADMIN' AND status = 'ACTIVE' ORDER BY created_at LIMIT 1)");
  fs.writeFileSync(`${DAY}/people.json`, JSON.stringify({ students, admin }));
}

async function day() {
  const own = mode === "own";
  if (!own && mode !== "one") throw new Error("one or own");
  const base = own ? OWN : ONE;
  const all = JSON.parse(fs.readFileSync(`${DAY}/people.json`, "utf-8"));
  const students = all.students.slice(own ? STUDENTS : 0).slice(0, STUDENTS);
  const net = base.startsWith("https:") ? https : http;
  const agent = new net.Agent({ keepAlive: true, maxSockets: 1000 });
  const problems = new Map();
  const took = { answer: [], public: [], page: [], read: [], submission: [] };
  const wait = (ms) => new Promise((go) => setTimeout(go, ms));
  const within = (ms) => Math.random() * ms;
  const at = encodeURIComponent(SLUG);

  /** One request. Anything but a 2xx is a problem, and nothing is asked twice. */
  function ask(kind, who, method, path, body) {
    const begun = performance.now();
    const headers = { Accept: path.startsWith("/api/") ? "application/json" : "text/html", ...(who?.cookie && { Cookie: who.cookie }), ...(own && { "X-Phone": who?.address ?? "203.0.113.200" }) };
    const data = body === undefined ? null : JSON.stringify(body);
    if (method !== "GET") Object.assign(headers, { Origin: ORIGIN, "X-CSRF-Token": who.csrf });
    if (data !== null) Object.assign(headers, { "Content-Type": "application/json", "Content-Length": Buffer.byteLength(data) });
    return new Promise((done) => {
      const end = (status, text) => {
        took[kind]?.push(performance.now() - begun);
        if (status >= 200 && status < 300) return done(text);
        const name = `${status} ${method} ${path.replace(/[0-9a-f-]{36}/g, ":id")} ${status === 0 ? text : (/"code":"([A-Z_]+)"/.exec(text)?.[1] ?? "")}`;
        problems.set(name, (problems.get(name) ?? 0) + 1);
        done(null);
      };
      const request = net.request(`${base}${path}`, { method, headers, agent, timeout: 30_000 }, (response) => {
        const parts = [];
        response.on("data", (part) => parts.push(part));
        response.on("end", () => end(response.statusCode, Buffer.concat(parts).toString("utf-8")));
        response.on("error", (error) => end(0, error.code ?? "broken off"));
      });
      request.on("timeout", () => request.destroy(Object.assign(new Error(), { code: "30 seconds" })));
      request.on("error", (error) => end(0, error.code ?? "no answer"));
      request.end(data);
    });
  }
  const api = async (kind, who, method, path, body) => {
    const text = await ask(kind, who, method, `/api/v1${path}`, body);
    return text ? JSON.parse(text) : null;
  };
  /** A page, and then together what it asks for. */
  const open = async (who, path, reads) => {
    await ask("page", who, "GET", path);
    await Promise.all(["/session", ...reads].map((read) => api("read", who, "GET", read)));
  };

  const PAGES = [
    [`/series/${at}`, ["/me/exams", "/me/listening"]],
    [`/exams/${at}`, [`/me/exams/${at}`, "/me"]],
    ["/me", ["/me", "/me/exams", "/me/listening", "/sessions"]],
    [`/series/${at}`, ["/me/exams", "/me/listening"]],
    [`/exams/${at}`, [`/me/exams/${at}`, "/me"]],
  ];

  async function student(who, begins, ends, handsIn) {
    const moments = PAGES.map(() => within(MINUTE - 2_000)).sort((a, b) => a - b);
    const started = performance.now();
    for (const [i, moment] of moments.entries()) {
      await wait(Math.max(0, moment - (performance.now() - started)));
      await open(who, ...PAGES[i]);
    }
    await begins;
    await wait(within(3_000));
    const attempt = await api("read", who, "POST", "/me/attempts", { series: SLUG });
    if (!attempt) return;
    const one = `/me/attempts/${attempt.id}`;
    await open(who, one, [one]);
    const paper = await api("read", who, "POST", `${one}/holder`, { after: null, as: null });
    if (!paper) return;
    let { seq } = paper;
    const answer = (question) => {
      if (question.kind === "essay") return { question: question.id, essay: "إجابة تجريبية ".repeat(1 + Math.floor(within(60))).slice(0, question.max_length) };
      return { question: question.id, choice: question.kind === "true_false" ? "true" : question.options[Math.floor(within(question.options.length))].id };
    };
    for (let i = 0; ; i += 1) {
      const pause = 3_000 + within(4_000);
      if (performance.now() + pause > ends.at) break;
      await wait(pause);
      seq += 1;
      await api("answer", who, "PUT", `${one}/answers`, { holder: paper.holder, seq, answers: [answer(paper.questions[i % paper.questions.length])] });
    }
    await ends.now;
    if (!handsIn) return;
    const submitted = await api("submission", who, "POST", `${one}/submission`, { holder: paper.holder, seq: seq + 1, answers: paper.questions.map(answer) });
    if (submitted && submitted.submitted_by !== "student") problems.set("an attempt was not handed in by its student", 1);
  }

  let over = false;
  /** An admin opens ten pages of the panel, and somebody without an account reads the public pages all the time. */
  async function admin() {
    const address = own ? "198.51.100.7" : undefined;
    for (const page of ["", "/series", "/exams", "/grading", "/series", "/questions", "/live", "/settings", "/exams", ""]) {
      await open({ ...all.admin, address }, `/admin${page}`, ["/admin/ping"]);
      await wait(MINUTE / 10);
    }
  }
  async function visitor() {
    const reads = ["/home", "/series", `/series/${at}`, `/series/${at}/lessons`, `/exams/${at}`, "/lectures", "/categories"];
    for (let i = 0; !over; i += 1) {
      await api("public", null, "GET", reads[i % reads.length]);
      await wait(200);
    }
  }

  const begun = performance.now();
  const ends = { at: begun + MINUTE + 5_000 + ANSWERING };
  ends.now = wait(ends.at - begun).then(() => fs.writeFileSync(`${DAY}/ended`, ""));
  const others = [admin(), visitor()];
  await Promise.all(students.map((who, i) =>
    student({ ...who, address: own ? `41.${32 + (i >> 6)}.${i & 63}.9` : undefined }, wait(MINUTE), ends, i % 2 === 0)));
  over = true;
  await Promise.all(others);
  agent.destroy();

  const of95 = (list) => Math.round(list.sort((a, b) => a - b)[Math.ceil(list.length * 0.95) - 1] ?? Number.POSITIVE_INFINITY);
  console.log(Object.entries(took).map(([kind, list]) => `${kind}: ${list.length}, 95 of 100 within ${of95(list)} ms`).join("; "));
  if (took.answer.length < 5 * STUDENTS) problems.set(`only ${took.answer.length} answers were stored`, 1);
  if (took.submission.length !== STUDENTS / 2) problems.set(`only ${took.submission.length} handed in`, 1);
  for (const kind of ["answer", "public"]) if (of95(took[kind]) >= LIMIT) problems.set(`${kind}: 95 of 100 take ${of95(took[kind])} ms, not under ${LIMIT}`, 1);
  for (const [problem, times] of problems) console.error(`${times} × ${problem}`);
  process.exit(problems.size === 0 ? 0 : 1);
}
