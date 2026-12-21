/**
 * A file's name inside Arabic text. A number and a Latin extension after an Arabic name would show
 * swapped («mp3.07»), so that end is kept left to right. An extension with no number before it follows
 * the direction of the name, which keeps the dot between the two. Neither end breaks over two lines.
 */
export function FileName({ name }: { name: string }) {
  const end = name.match(/[\d٠-٩]*\.[a-z0-9]{1,5}$/i)?.[0] ?? "";
  const numbered = end !== "" && !end.startsWith(".");
  return (
    <bdi className="[overflow-wrap:anywhere]">
      {name.slice(0, name.length - end.length)}
      <wbr />
      <span dir={numbered ? "ltr" : undefined} className="whitespace-nowrap">
        {end}
      </span>
    </bdi>
  );
}
