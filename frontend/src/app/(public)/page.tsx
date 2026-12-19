import { ComingSoon } from "@/components/layout/coming-soon";
import { strings } from "@/lib/strings";

const title = strings.layout.items.home;

// The home page keeps the site name as its whole title (root layout default).

/** `/`: a coming-soon page in 001 (`contracts/ui-routes.md`). */
export default function Page() {
  return <ComingSoon title={title} />;
}
