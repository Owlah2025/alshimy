import type { Metadata } from "next";
import { SearchView } from "@/components/public/search-view";
import { strings } from "@/lib/strings";

/** Kept out of search engines (FR-034): what it lists has pages of its own. */
export const metadata: Metadata = { title: strings.layout.items.search, robots: { index: false, follow: true } };

/** `/search` (Search artboard, without سؤال وجواب until 006). The browser searches (research R7). */
export default function SearchPage() {
  return <SearchView />;
}
