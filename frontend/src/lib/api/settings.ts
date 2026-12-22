import type { PublicSettings } from "../../config/site";
import { adminRequest } from "./admin";

/** The settings and the admins list (`specs/002-content-admin/contracts/http-api.md`). */

export type SiteSettings = PublicSettings & {
  about_text: string;
  mosque_address: string | null;
  mosque_map_url: string | null;
  sheikh_role_line: string | null;
  version: number;
  updated_at: string;
};

/** What the form sends: the record without what the server keeps. */
export type SiteSettingsInput = Omit<SiteSettings, "version" | "updated_at">;

export type AdminEntry = {
  email: string;
  status: "active" | "pending";
  name: string | null;
  self: boolean;
  added_at: string;
  /** Pending with an account already: only the new password is missing (BR-A6). */
  needs_new_password: boolean;
};

export const settingsApi = {
  save: (version: number, input: SiteSettingsInput) =>
    adminRequest<SiteSettings>("PUT", "/site-settings", { version, body: input }),
  addAdmin: (email: string) => adminRequest<AdminEntry>("POST", "/admins", { body: { email } }),
  removeAdmin: (email: string) => adminRequest<void>("DELETE", `/admins/${encodeURIComponent(email)}`),
};
