import type { Metadata } from "next";
import Link from "next/link";
import { PageHeader } from "@/components/admin/page-header";
import { PlaylistImport } from "@/components/admin/playlist-import";
import { Button } from "@/components/ui/button";
import { adminGet } from "@/lib/api/admin-server";
import type { Term } from "@/lib/api/content";
import { strings } from "@/lib/strings";

const copy = strings.playlist;

export const metadata: Metadata = { title: copy.title };

/** `/admin/import`: a series from a YouTube playlist (`specs/004-youtube/contracts/ui-routes.md`). */
export default async function Page() {
  const categories = await adminGet<{ data: Term[] }>("/categories");
  return (
    <>
      <PageHeader
        title={copy.title}
        subtitle={copy.subtitle}
        actions={
          <Button asChild variant="secondary" size="sm" className="border-input bg-card text-small font-medium text-primary dark:text-foreground">
            <Link href="/admin/series/new">{copy.byHand}</Link>
          </Button>
        }
      />
      <PlaylistImport categories={categories.data} />
    </>
  );
}
