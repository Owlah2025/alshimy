import type { strings } from "@/lib/strings";
import { adminRequest } from "./admin";
import type { Attention } from "./admin-questions";
import type { LiveStream } from "./public-types";

/** «الرئيسية» of the panel (`specs/006-ask-the-sheikh/contracts/http-api.md`, *dashboard*). */

export type ServiceState = "ok" | "warn" | "bad" | "off";

export type ActivityKind = keyof typeof strings.board.sentences;

export type Activity = {
  at: string;
  kind: ActivityKind;
  /** Null for what the site did itself. */
  by: string | null;
  /** A title of a lesson or a series, never a word of a question. */
  text: string | null;
  link: string | null;
};

export type Services = {
  youtube: { state: ServiceState; used: number; limit: number; checked_at: string | null; problem: string | null };
  /** `limit` is 0 without one. `full`: answers wait for the next day. */
  email: { state: ServiceState; sent: number; limit: number; waiting: number; full: boolean };
  /** `since`: when the bot stopped answering. */
  telegram: { state: ServiceState; waiting: number; since: string | null; checked_at: string | null };
  storage: { state: ServiceState; bytes: number; dollars: number; checked_at: string | null };
  /** `link`: the lesson whose film failed first. */
  video: { state: ServiceState; failed: number; link: string | null; preparing: number; waiting: number };
  backup: { state: ServiceState; at: string | null };
};

export type Waiting = Attention & {
  oldest_question_at: string | null;
  oldest_grading_at: string | null;
  /** Admins for whose new password the tries of a code were used up in the last 24 hours. */
  guessed: string[];
  lessons_why: { marked: number; lectures: number; missing: number; films: number };
};

/** `plays_before`: of the seven days before, once plays were counted for fourteen. */
export type Week = { plays: number; plays_before: number | null; questions_answered: number; questions_received: number } & {
  accounts: number;
  accounts_before: number;
  exams_submitted: number;
  exams_passed: number;
};

export type Board = {
  /** The name of who asks. */
  admin: string;
  live: LiveStream | null;
  hero: { title: string } | null;
  attention: Waiting;
  week: Week;
  activity: Activity[];
  services: Services;
};

/** The question does not keep the session open. */
export const readBoard = () => adminRequest<Board>("GET", "/dashboard");
