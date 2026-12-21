/**
 * A file's name inside Arabic text. An Arabic name ends in a number and a Latin extension, which the
 * text direction would show swapped («mp3.07»), so that end is kept together, left to right.
 */
export function FileName({ name }: { name: string }) {
  const end = name.match(/\d*\.[a-z0-9]{1,5}$/i)?.[0] ?? "";
  return (
    <bdi className="break-all">
      {name.slice(0, name.length - end.length)}
      {end ? <bdi dir="ltr">{end}</bdi> : null}
    </bdi>
  );
}
