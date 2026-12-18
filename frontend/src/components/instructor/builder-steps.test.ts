import assert from "node:assert/strict";
import { test } from "node:test";

import { AUTHORING_SECTION_ORDER } from "./authoring-plan";
import {
  STEP_SLUG,
  lessonFromSearch,
  searchForStep,
  stepFromSearch,
  stepNeighbours,
} from "./builder-steps";

const ALL = AUTHORING_SECTION_ORDER;

test("every builder step has its own stable slug", () => {
  const slugs = ALL.map((key) => STEP_SLUG[key]);
  assert.deepEqual(slugs, ["basics", "academic", "cover", "curriculum", "pricing", "publish"]);
  assert.equal(new Set(slugs).size, slugs.length);
});

test("a deep link opens the step it names, otherwise where the work continues", () => {
  assert.equal(stepFromSearch("?step=pricing", ALL, "BASICS"), "PRICING");
  assert.equal(stepFromSearch("?step=Curriculum&lesson=l1", ALL, "BASICS"), "CURRICULUM");
  assert.equal(stepFromSearch("", ALL, "DETAILS"), "DETAILS");
  assert.equal(stepFromSearch("?step=nonsense", ALL, "PREVIEW"), "PREVIEW");
  // A step this course does not show is never opened, whatever the link says.
  const withoutDetails = ALL.filter((key) => key !== "DETAILS");
  assert.equal(stepFromSearch("?step=academic", withoutDetails, "CURRICULUM"), "CURRICULUM");
  assert.equal(stepFromSearch("", withoutDetails, "DETAILS"), "BASICS");
});

test("the address keeps what the builder does not own and drops a stale lesson", () => {
  assert.equal(searchForStep("?tab=x", "PRICING"), "?tab=x&step=pricing");
  assert.equal(searchForStep("?step=curriculum&lesson=l1", "PRICING"), "?step=pricing");
  assert.equal(searchForStep("?step=basics", "CURRICULUM", "l2"), "?step=curriculum&lesson=l2");
  assert.equal(searchForStep("?step=curriculum&lesson=l1", "CURRICULUM"), "?step=curriculum&lesson=l1");
  assert.equal(searchForStep("?step=curriculum&lesson=l1", "CURRICULUM", null), "?step=curriculum");
  assert.equal(lessonFromSearch("?lesson=abc"), "abc");
  assert.equal(lessonFromSearch("?lesson="), null);
  assert.equal(lessonFromSearch(""), null);
});

test("previous and next follow the steps the course shows", () => {
  assert.deepEqual(stepNeighbours(ALL, "BASICS"), { previous: undefined, next: "DETAILS" });
  assert.deepEqual(stepNeighbours(ALL, "REVIEW"), { previous: "PRICING", next: undefined });
  const withoutDetails = ALL.filter((key) => key !== "DETAILS");
  assert.deepEqual(stepNeighbours(withoutDetails, "BASICS"), { previous: undefined, next: "PREVIEW" });
  assert.deepEqual(stepNeighbours(ALL, "CURRICULUM"), { previous: "PREVIEW", next: "PRICING" });
});
