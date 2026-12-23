import assert from "node:assert/strict";
import { test } from "node:test";
import { inOneOrder } from "./e2e-page-data";

const script = (kind: 1 | 3, text: string) => `<script>self.__next_f.push([${kind},${JSON.stringify(text)}])</script>`;
const page = (...pieces: string[]) => `<html><body><p>درس تجريبي</p>${pieces.join("")}</body></html>`;
const longText = (number: string, text: string) => `${number}:T${Buffer.byteLength(text).toString(16)},${text}`;

/** Longer than 1,024 characters, with lines that begin like rows. */
const LONG = `نص تجريبي\n12:30 الباب الأول\n1f:["ليس صفا"]\n${"كلمة ".repeat(300)}`;

test("rows in another order, with other numbers, are the same page", () => {
  const one = page(script(1, '0:["$","p",null,{"children":"$L1"}]\n1:"درس"\n'), script(1, '2:["$@3"]\n'));
  const other = page(script(1, '0:["$","p",null,{"children":"$La"}]\nb:["$@c"]\n'), script(1, 'a:"درس"\n'));
  assert.deepEqual(inOneOrder(one), inOneOrder(other));
});

test("a row after a long text loses its number too", () => {
  const one = page(script(1, `0:"$1"\n${longText("1", LONG)}2:"بعده"\n3:"آخر"\n`));
  const other = page(script(1, `0:"$2"\n1:"بعده"\n${longText("2", LONG)}3:"آخر"\n`));
  assert.deepEqual(inOneOrder(one), inOneOrder(other));
  assert.ok(inOneOrder(one).rows.includes('"بعده"'));
});

test("a long text keeps every line as it is", () => {
  assert.ok(inOneOrder(page(script(1, longText("1", LONG)))).rows.includes(`T${LONG}`));
  const changed = LONG.replace("12:30", "13:30");
  assert.notDeepEqual(inOneOrder(page(script(1, longText("1", LONG)))), inOneOrder(page(script(1, longText("1", changed)))));
});

test("a letter that is cut between two scripts is put together", () => {
  const bytes = Buffer.from(`${longText("1", LONG)}2:"بعده"\n`);
  const cut = bytes.indexOf(Buffer.from("كلمة")) + 1;
  const pieces = [bytes.subarray(0, cut), bytes.subarray(cut)].map((piece) => script(3, piece.toString("base64")));
  assert.deepEqual(inOneOrder(page(...pieces)), inOneOrder(page(script(1, bytes.toString("utf-8")))));
});

test("other data, one row more and other markup are seen", () => {
  const base = inOneOrder(page(script(1, '0:"a"\n1:"b"\n')));
  assert.notDeepEqual(inOneOrder(page(script(1, '0:"a"\n1:"c"\n'))), base);
  assert.notDeepEqual(inOneOrder(page(script(1, '0:"a"\n1:"b"\n2:"b"\n'))), base);
  assert.notDeepEqual(inOneOrder(page(script(1, '0:"a"\n1:"b"\n')).replace("<p>", "<p hidden>")), base);
});

test("data that is not understood is refused", () => {
  for (const broken of ["no number here", "zz:1\n", "1:Tzz,abc", "1:Tff,short"]) {
    assert.throws(() => inOneOrder(page(script(1, broken))), /of the page's data/, broken);
  }
});
