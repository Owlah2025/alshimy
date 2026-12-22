import { adminRequest } from "./admin";

/** The weekly schedule as an admin keeps it (`specs/003-public-site/contracts/http-api.md`). */

export type ScheduleEntry = {
  id: string;
  /** 1 for Saturday to 7 for Friday. */
  weekday: number;
  time_text: string;
  title: string;
  /** `public` is whether visitors can open the series now. */
  series: { id: string; title: string; public: boolean } | null;
  note: string;
  active: boolean;
  notice: string | null;
  /** The last day, in Cairo, on which the notice shows. */
  notice_until: string | null;
  notice_ended: boolean;
  cancelled: boolean;
  version: number;
};

/** An empty `series_id`, `notice` or `notice_until` takes that part away. */
export type ScheduleInput = {
  weekday: number;
  time_text: string;
  title: string;
  series_id: string;
  note: string;
  active: boolean;
  notice: string;
  notice_until: string;
  cancelled: boolean;
};

type Entries = { data: ScheduleEntry[] };
type Versioned = { id: string; version: number };

export const scheduleApi = {
  list: () => adminRequest<Entries>("GET", "/schedule").then((body) => body.data),
  create: (body: ScheduleInput) => adminRequest<ScheduleEntry>("POST", "/schedule", { body }),
  update: (entry: Versioned, body: ScheduleInput) =>
    adminRequest<ScheduleEntry>("PATCH", `/schedule/${entry.id}`, { body, version: entry.version }),
  delete: (entry: Versioned) => adminRequest<null>("DELETE", `/schedule/${entry.id}`, { version: entry.version }),
  /** The whole order, every entry named once. */
  order: (ids: string[]) => adminRequest<Entries>("POST", "/schedule/order", { body: { ids } }).then((body) => body.data),
};
