import assert from "node:assert/strict";
import { test } from "node:test";
import { shownAward } from "./awards";
import { strings } from "./strings";

test("until 008 no series shows its award to a visitor", () => {
  for (const award of ["none", "ijazah", "certificate"] as const) {
    assert.equal(strings.public.series.award[shownAward(award)], null);
    assert.equal(strings.public.home.award[shownAward(award)], null);
  }
});

test("the words of the forms, of «حسابي» and of the exams name no certificate and no ijazah", () => {
  const words = JSON.stringify([strings.auth, strings.account, strings.exams]);
  assert.doesNotMatch(words, /[إا]جاز|شهاد/);
});
