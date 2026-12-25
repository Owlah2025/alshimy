import Link from "next/link";
import { Button } from "@/components/ui/button";
import { strings } from "@/lib/strings";

const copy = strings.content.item;

/** The pages of a long admin list: links, or buttons where the page is not in the address. */
export function Pager({
  page,
  pages,
  label,
  ...way
}: { page: number; pages: number; label: string } & ({ hrefOf: (page: number) => string } | { onPage: (page: number) => void })) {
  if (pages <= 1) return null;
  const step = (target: number, text: string) =>
    "hrefOf" in way ? (
      <Button asChild variant="secondary" size="sm">
        <Link href={way.hrefOf(target)}>{text}</Link>
      </Button>
    ) : (
      <Button type="button" variant="secondary" size="sm" onClick={() => way.onPage(target)}>
        {text}
      </Button>
    );
  return (
    <nav aria-label={label} className="mt-4 flex items-center justify-center gap-3 text-small">
      {page > 1 ? step(page - 1, copy.previous) : null}
      <span>{copy.page(page, pages)}</span>
      {page < pages ? step(page + 1, copy.next) : null}
    </nav>
  );
}
