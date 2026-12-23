/**
 * Compares two copies of one public page (visibility.spec.ts).
 *
 * Next.js sends a page's data in rows, numbered in the order in which they are ready, so two copies may
 * differ in that alone. `inOneOrder` gives all of a page with its rows in one order and without their
 * numbers. What it cannot read it refuses: a page that is not understood must fail a test, not pass it.
 */

const SCRIPT = /<script>self\.__next_f\.push\(\[(1|3),(".*?")\]\)<\/script>/g;
const NEW_LINE = 0x0a;
const COLON = 0x3a;
const COMMA = 0x2c;
const TEXT_ROW = 0x54; // "T"

/** A reference to another row, "$1f", "$L1f" or "$@1f", without the row's number. */
const REFERENCE = /"\$([L@]?)[0-9a-f]+"/g;

export function inOneOrder(source: string): { markup: string; rows: string[] } {
  // One letter may be cut between two scripts; such a piece is sent as base64. So the pieces are put
  // together as bytes, not as text.
  const data = Buffer.concat(
    [...source.matchAll(SCRIPT)].map(([, kind, text]) => Buffer.from(JSON.parse(text) as string, kind === "3" ? "base64" : "utf-8"))
  );
  return { markup: source.replace(SCRIPT, ""), rows: readRows(data).sort() };
}

/**
 * A row is `<number>:<content>` and a new line, except a long text, which is
 * `<number>:T<length in bytes>,<text>` with nothing after it: the next row begins at once.
 */
function readRows(data: Buffer): string[] {
  const rows: string[] = [];
  let at = 0;
  while (at < data.length) {
    const colon = data.indexOf(COLON, at);
    if (colon < 0 || !/^[0-9a-f]*$/.test(data.toString("utf-8", at, colon))) {
      throw new Error(`row ${rows.length} of the page's data has no number`);
    }
    at = colon + 1;
    if (data[at] === TEXT_ROW) {
      const comma = data.indexOf(COMMA, at);
      const length = data.toString("utf-8", at + 1, comma);
      const end = comma + 1 + parseInt(length, 16);
      if (comma < 0 || !/^[0-9a-f]+$/.test(length) || end > data.length) {
        throw new Error(`row ${rows.length} of the page's data is a text without its length`);
      }
      rows.push(`T${data.toString("utf-8", comma + 1, end)}`);
      at = end;
      continue;
    }
    const newLine = data.indexOf(NEW_LINE, at);
    const end = newLine < 0 ? data.length : newLine;
    rows.push(data.toString("utf-8", at, end).replace(REFERENCE, '"$$$1"'));
    at = end + 1;
  }
  return rows;
}
