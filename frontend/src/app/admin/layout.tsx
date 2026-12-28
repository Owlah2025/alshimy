import type { Metadata } from "next";
import { AdminHeader, AdminSidebar } from "@/components/layout/admin-sidebar";
import { AttentionProvider } from "@/components/admin/attention";
import { KeepSignedIn } from "@/components/admin/keep-signed-in";
import { UploadLine } from "@/components/admin/upload-line";
import { requireAdmin } from "@/lib/identity/require-admin";
import { strings } from "@/lib/strings";
import { UploadProvider } from "@/lib/upload/upload-provider";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: { default: strings.admin.title, template: `%s · ${strings.admin.title}` },
  robots: { index: false, follow: false },
};

/**
 * The admin layout (`contracts/ui-routes.md`). Nothing below renders until the API answers 204 to
 * `GET /api/v1/admin/ping` for this visitor. From 1024px the sidebar takes `flex: 1 1 248px` and the
 * content `flex: 999 1 560px`; below that the sidebar's list is behind the button in the admin bar.
 * The films that this browser sends live here, above the pages (spec 005).
 */
export default async function AdminLayout({ children }: { children: React.ReactNode }) {
  await requireAdmin();
  return (
    <UploadProvider>
      <AttentionProvider>
        <div className="flex min-h-dvh flex-col bg-background lg:flex-row">
          <KeepSignedIn />
          <AdminHeader />
          <div className="hidden flex-[1_1_248px] bg-sh-navy-900 lg:block">
            <AdminSidebar />
          </div>
          <div className="flex min-w-0 flex-1 flex-col lg:flex-[999_1_560px]">
            <main id="main" tabIndex={-1} className="min-w-0 flex-1 px-4 py-8 focus:outline-none sm:px-8 lg:py-10">
              {children}
            </main>
            <UploadLine />
          </div>
        </div>
      </AttentionProvider>
    </UploadProvider>
  );
}
