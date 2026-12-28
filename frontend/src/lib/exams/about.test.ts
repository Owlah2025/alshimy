import assert from "node:assert/strict";
import { test } from "node:test";
import { examFacts, examRules } from "./about";

const exam = { questions: 7, essays: 2, duration_min: 20, pass_pct: 60, max_attempts: 3, series: { award: "ijazah" as const } };

test("the line of facts is the one of the artboard", () => {
  assert.equal(examFacts(exam), "7 أسئلة (منها 2 مقالي) · 20 دقيقة · النجاح 60% · 3 محاولات");
  assert.equal(examFacts({ ...exam, essays: 0, max_attempts: 1 }), "7 أسئلة · 20 دقيقة · النجاح 60% · محاولة واحدة");
  assert.equal(examFacts({ ...exam, questions: 2, essays: 2 }), "سؤالين (كلها مقالي) · 20 دقيقة · النجاح 60% · 3 محاولات");
});

test("the rules name what is in the exam, and an essay only when there is one", () => {
  assert.equal(
    examRules(exam),
    "فيه 5 أسئلة اختيار وسؤالين مقاليين. الاختيار بيتصحح على طول، والمقالي بيصححه الشيخ أو المشرف، فالنتيجة النهائية بتظهر بعد التصحيح. الوقت بيبدأ أول ما تدوس ابدأ، ومش بيقف لو قفلت الصفحة. طلب الإجازة هيفتح قريب، ونتيجتك محفوظة.",
  );
  const plain = examRules({ ...exam, essays: 0, series: { award: "none" } });
  assert.equal(plain, "فيه 7 أسئلة اختيار. بيتصحح على طول، والنتيجة بتظهر أول ما تسلّم. الوقت بيبدأ أول ما تدوس ابدأ، ومش بيقف لو قفلت الصفحة.");
  const essays = examRules({ ...exam, questions: 1, essays: 1, series: { award: "none" } });
  assert.match(essays, /^فيه سؤال مقالي\. المقالي بيصححه/);
});
