import type { ReactNode } from "react";
import { RoleWorkspaceShell } from "@/components/layout/role-workspace-shell";
import { UploadManagerProvider } from "@/components/instructor/upload-manager-provider";
import { UploadQueueIndicator } from "@/components/instructor/upload-queue-indicator";

export default function InstructorLayout({ children }: { children: ReactNode }) {
  return (
    <UploadManagerProvider>
      <RoleWorkspaceShell role="INSTRUCTOR">{children}</RoleWorkspaceShell>
      <UploadQueueIndicator />
    </UploadManagerProvider>
  );
}
