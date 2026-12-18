import assert from "node:assert/strict";
import test from "node:test";
import { catalogueCopy } from "../../components/catalog/catalogue-copy";
import { pluralUnit } from "./plural";

test("a lesson count reads in the form its number asks for", () => {
  assert.equal(pluralUnit(1, "en", catalogueCopy.en.lessonUnit), "lesson");
  assert.equal(pluralUnit(0, "en", catalogueCopy.en.lessonUnit), "lessons");
  assert.equal(pluralUnit(7, "en", catalogueCopy.en.lessonUnit), "lessons");
  assert.equal(pluralUnit(1, "ar", catalogueCopy.ar.lessonUnit), "درس");
  assert.equal(pluralUnit(5, "ar", catalogueCopy.ar.lessonUnit), "دروس");
  assert.equal(pluralUnit(12, "ar", catalogueCopy.ar.lessonUnit), "درساً");
  assert.equal(pluralUnit(100, "ar", catalogueCopy.ar.lessonUnit), "درس");
});
