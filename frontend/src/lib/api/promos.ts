import { adminRequest } from "./admin";
import type { StoredFile } from "./content";

/** The announcements of the front page (`specs/004-youtube/contracts/http-api.md`). */

export type Promo = {
  id: string;
  title: string;
  subtitle: string;
  image: StoredFile | null;
  /** A path of this site, or an https address. */
  link: string;
  /** Empty for «التفاصيل». */
  button_label: string;
  /** The first and the last day, in Cairo. */
  starts_on: string;
  ends_on: string;
  when: "now" | "later" | "over";
  /** The one that the site shows today. */
  shown: boolean;
  version: number;
};

/** Without `image_asset_id` the picture stays; null takes it away. */
export type PromoInput = Pick<Promo, "title" | "subtitle" | "link" | "button_label" | "starts_on" | "ends_on"> & {
  image_asset_id?: string | null;
};

type Versioned = { id: string; version: number };

export const promosApi = {
  list: () => adminRequest<{ data: Promo[] }>("GET", "/promos").then((body) => body.data),
  create: (body: PromoInput) => adminRequest<Promo>("POST", "/promos", { body }),
  update: (promo: Versioned, body: PromoInput) => adminRequest<Promo>("PATCH", `/promos/${promo.id}`, { body, version: promo.version }),
  delete: (promo: Versioned) => adminRequest<null>("DELETE", `/promos/${promo.id}`, { version: promo.version }),
};
