import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { ar } from "../../lib/i18n/dictionaries/ar";
import { en } from "../../lib/i18n/dictionaries/en";
import { courseOwnership } from "./course-ownership";
import { learningStatusDetail, sectionAccessScope } from "./learning-label-sets";

test("a Course-wide Student's card says Full course and gives no counts", () => {
  assert.deepEqual(courseOwnership({ scope: "COURSE" }, en.learning), { kind: "COURSE", label: "Full course" });
  assert.deepEqual(courseOwnership({ scope: "COURSE" }, ar.learning), { kind: "COURSE", label: "المقرر كاملًا" });
});

test("a Section-scoped Student's card counts owned Sections and points at the store for the rest", () => {
  assert.deepEqual(courseOwnership({ scope: "SECTIONS", owned_sections: 2, total_sections: 4 }, en.learning), {
    kind: "SECTIONS",
    label: "2 of 4 sections",
    hint: "Other sections of this course are in the store.",
  });
  // Western digits in Arabic too.
  assert.equal(courseOwnership({ scope: "SECTIONS", owned_sections: 2, total_sections: 4 }, ar.learning)?.label, "الأقسام: 2 من 4");
  // Owning every Section listed is still Section ownership, but there is nothing more to buy.
  assert.deepEqual(courseOwnership({ scope: "SECTIONS", owned_sections: 3, total_sections: 3 }, en.learning), {
    kind: "SECTIONS",
    label: "3 of 3 sections",
    hint: undefined,
  });
});

test("a Student who owns no Section, only kept Lessons, is told exactly that", () => {
  assert.deepEqual(courseOwnership({ scope: "SECTIONS", owned_sections: 0, total_sections: 3 }, en.learning), {
    kind: "KEPT",
    label: "Lessons kept for you",
  });
});

test("no access in the payload means nothing is claimed", () => {
  assert.equal(courseOwnership(undefined, en.learning), null);
});

test("the dashboard card renders the ownership the server sent", () => {
  let directory = process.cwd();
  while (!fs.existsSync(path.join(directory, "src", "app"))) directory = path.dirname(directory);
  const page = fs.readFileSync(path.join(directory, "src", "app", "[locale]", "learn", "dashboard", "page.tsx"), "utf8");
  assert.match(page, /courseOwnership\(course\.access, dictionary\.learning\)/);
  assert.match(page, /data-testid="course-ownership"/);
  assert.match(page, /data-ownership=\{ownership\.kind\}/);
});

test("a Student who owns only some Sections is never told they can open every lesson", () => {
  assert.equal(learningStatusDetail("active", en.learning), "You can open every lesson.");
  assert.equal(learningStatusDetail("active", en.learning, "SECTIONS"), "You can open every lesson in the sections you own.");
  assert.equal(learningStatusDetail("active", ar.learning, "SECTIONS"), "يمكنك فتح كل دروس الأقسام التي تملكها.");
  // Owning no Section at all, only kept Lessons, is said as such, not as "the sections you own".
  assert.equal(learningStatusDetail("active", en.learning, "KEPT"), "You can open the lessons kept for you.");
  assert.equal(learningStatusDetail("active", ar.learning, "KEPT"), "يمكنك فتح الدروس المحفوظة لك.");
  // Expired says expired, whatever was owned.
  assert.equal(learningStatusDetail("expired", en.learning, "SECTIONS"), en.learning.expiredDetail);
  assert.equal(learningStatusDetail("expired", en.learning, "KEPT"), en.learning.expiredDetail);
  assert.equal(sectionAccessScope([{ access: "owned" }, { access: "owned" }]), "COURSE");
  assert.equal(sectionAccessScope([{ access: "owned" }, { access: "not_owned" }]), "SECTIONS");
  assert.equal(sectionAccessScope([{ access: "owned" }, { access: "kept" }]), "SECTIONS");
  assert.equal(sectionAccessScope([{ access: "kept" }, { access: "not_owned" }]), "KEPT");
  assert.equal(sectionAccessScope([{ access: "not_owned" }]), "SECTIONS");
  assert.equal(sectionAccessScope(undefined), "COURSE");
  assert.equal(sectionAccessScope([{}]), "COURSE");
});
