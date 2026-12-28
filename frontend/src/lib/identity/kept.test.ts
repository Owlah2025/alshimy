import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { strings } from "../strings";
import { ADDRESS_DAYS, SIGN_UP_HOURS } from "./kept";

const server = (path: string) => readFileSync(join(process.cwd(), "../backend", path), "utf8");

test("«الخصوصية» promises the times that the server keeps", () => {
  assert.equal(/^const AddressDays = (\d+)$/m.exec(server("internal/email/repository.go"))?.[1], String(ADDRESS_DAYS));
  const form = /^\s*codeFormKeptFor\s*= (\d+) \* time\.Hour$/m.exec(server("internal/identity/email_codes.go"))?.[1];
  // The job runs every hour, so a form that is over goes at most an hour later.
  assert.equal(Number(form) + 1, SIGN_UP_HOURS);
  const text = strings.public.privacy.deleting.text(ADDRESS_DAYS, SIGN_UP_HOURS);
  assert.match(text, /حتى 7 أيام،/);
  assert.match(text, /خلال 24 ساعة\./);
});
