import type { Metadata } from "next";
import { AdminHeader, AdminSidebar } from "@/components/layout/admin-sidebar";
import { KeepSignedIn } from "@/components/admin/keep-signed-in";
import { requireAdmin } from "@/lib/identity/require-admin";
import { strings } from "@/lib/strings";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: { default: strings.admin.title, template: `%s · ${strings.admin.title}` },
  robots: { index: false, follow: false },
};

/**
 * The admin layout (`contracts/ui-routes.md`). Nothing below renders until the API answers 204 to
 * `GET /api/v1/admin/ping` for this visitor. From 1024px the sidebar takes `flex: 1 1 248px` and the
 * content `flex: 999 1 560px`; below that the sidebar's list is behind the button in the admin bar.
 */
export default async function AdminLayout({ children }: { children: React.ReactNode }) {
  await requireAdmin();
  return (
    <div className="min-h-dvh bg-background lg:flex">
      <KeepSignedIn />
      <AdminHeader />
      <div className="hidden flex-[1_1_248px] bg-sh-navy-900 lg:block">
        <AdminSidebar />
      </div>
      <main id="main" tabIndex={-1} className="min-w-0 flex-[999_1_560px] px-4 py-8 focus:outline-none sm:px-8 lg:py-10">
        {children}
      </main>
    </div>
  );
}
