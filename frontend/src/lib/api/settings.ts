import type { PublicSettings } from "../../config/site";
import { adminRequest } from "./admin";
import type { ChannelProblem } from "./admin-live";

/** The settings and the admins list (`specs/002-content-admin/contracts/http-api.md`). */

export type SiteSettings = PublicSettings & {
  about_text: string;
  mosque_address: string | null;
  mosque_map_url: string | null;
  sheikh_role_line: string | null;
  /** What YouTube knows of the link in `youtube_url`. Both are null until the site has looked at a new one. */
  youtube_channel: { title: string } | null;
  youtube_channel_problem: ChannelProblem | null;
  /** The bot that brings answers (spec 006, D13), or null while there is none. */
  telegram_bot: { works: boolean } | null;
  version: number;
  updated_at: string;
} & QuestionSettings;

/** «الأسئلة» of the settings (spec 006, FR-043). What a form does not send stays as it is. */
export type QuestionSettings = {
  question_intake_open: boolean;
  question_closed_message: string;
  question_daily_limit: number;
  question_intro: string;
  answers_by_telegram: boolean;
};

/** What عام and القنوات send: the record without what the server keeps and what another tab changes. */
export type SiteSettingsInput = Omit<
  SiteSettings,
  "version" | "updated_at" | "youtube_channel" | "youtube_channel_problem" | "telegram_bot" | keyof QuestionSettings
>;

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
  save: (version: number, input: SiteSettingsInput & Partial<QuestionSettings>) =>
    adminRequest<SiteSettings>("PUT", "/site-settings", { version, body: input }),
  addAdmin: (email: string) => adminRequest<AdminEntry>("POST", "/admins", { body: { email } }),
  removeAdmin: (email: string) => adminRequest<void>("DELETE", `/admins/${encodeURIComponent(email)}`),
};
