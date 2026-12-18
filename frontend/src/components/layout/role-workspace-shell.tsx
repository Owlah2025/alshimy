"use client";

import type { ReactNode } from "react";
import {
  Activity,
  Archive,
  BookOpen,
  Building2,
  ChartColumn,
  ClipboardCheck,
  Contact,
  CreditCard,
  Flag,
  GraduationCap,
  House,
  Mail,
  Package,
  TriangleAlert,
  UserRound,
  Users,
  Wrench,
  type LucideIcon,
} from "lucide-react";
import { useLocale } from "@/lib/i18n/locale-provider";
import { AppSidebarShell, type SidebarGroup } from "./app-sidebar";
import {
  roleWorkspaceNavigation,
  type WorkspaceNavigationKey,
  type WorkspaceRole,
} from "./role-workspace-navigation";
import { groupAdminNavigation } from "./sidebar-model";

const ICONS: Record<WorkspaceNavigationKey, LucideIcon> = {
  adminHome: House,
  adminAnalytics: ChartColumn,
  courseReview: ClipboardCheck,
  adminCourses: BookOpen,
  academicCatalog: Building2,
  subjectDemand: GraduationCap,
  bundles: Package,
  courseAccess: CreditCard,
  courseLifecycle: Archive,
  reportedContent: Flag,
  staffOperations: Wrench,
  adminUsers: Users,
  adminAudit: Activity,
  adminEmailDeliveries: Mail,
  adminMediaFailures: TriangleAlert,
  adminInstructorProfiles: Contact,
  instructorStudio: BookOpen,
  instructorDashboard: House,
  instructorProfile: UserRound,
  courseBuilder: BookOpen,
};

/**
 * The Admin and Instructor workspace frame: the unified sidebar (D-119 item 13) over the same
 * entries the workspace navigation always offered, then the page. Like the V3 prototype, a
 * workspace has no site footer: the public site's footer belongs to the public site.
 */
export function RoleWorkspaceShell({
  role,
  children,
}: {
  role: WorkspaceRole;
  children: ReactNode;
}) {
  const { locale, dir, t } = useLocale();
  const labels: Record<WorkspaceNavigationKey, string> = {
    adminHome: t.nav.sidebarLabels.adminHome,
    adminAnalytics: t.nav.adminAnalytics,
    courseReview: t.nav.courseReview,
    adminCourses: t.nav.adminCourses,
    academicCatalog: t.nav.sidebarLabels.academicCatalog,
    subjectDemand: t.nav.subjectDemand,
    bundles: t.adminBundles.title,
    courseAccess: t.nav.sidebarLabels.courseAccess,
    courseLifecycle: t.nav.courseLifecycle,
    reportedContent: t.nav.reportedContent,
    staffOperations: t.nav.staffOperations,
    adminUsers: t.nav.adminUsers,
    adminAudit: t.nav.sidebarLabels.adminAudit,
    adminEmailDeliveries: t.nav.adminEmailDeliveries,
    adminMediaFailures: t.nav.adminMediaFailures,
    adminInstructorProfiles: t.nav.adminInstructorProfiles,
    instructorStudio: t.nav.instructorStudio,
    instructorDashboard: t.nav.sidebarLabels.instructorDashboard,
    instructorProfile: t.nav.instructorProfile,
    courseBuilder: t.nav.sidebarLabels.courseBuilder,
  };

  const items = roleWorkspaceNavigation(role, locale);
  const toEntry = (item: (typeof items)[number]) => ({
    key: item.key,
    href: item.href,
    label: labels[item.key],
    icon: ICONS[item.key],
  });
  // Every role's entries sit under a heading, as in the V3 prototype; the Admin's sixteen need three.
  const groups: SidebarGroup[] =
    role === "ADMIN"
      ? groupAdminNavigation(items).map(({ group, items: grouped }) => ({
          key: group,
          heading: t.nav.sidebarGroups[group],
          entries: grouped.map(toEntry),
        }))
      : [{ key: "workspace", heading: t.nav.sidebarGroups.teach, entries: items.map(toEntry) }];

  return (
    <AppSidebarShell navLabel={t.nav.workspaceNavigation} groups={groups} testID="workspace-sidebar" dir={dir}>
      {children}
    </AppSidebarShell>
  );
}
