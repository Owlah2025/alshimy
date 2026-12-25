/** The accounts that the e2e seeder creates (`backend/cmd/e2e-seed`). */
export type SeededPrincipal = {
  email: string;
  accountID: string;
};

export const ADMIN: SeededPrincipal = {
  email: "admin@example.test",
  accountID: "a0000000-0000-0000-0000-000000000000",
};

export const STUDENT: SeededPrincipal = {
  email: "student@example.test",
  accountID: "a7000000-0000-0000-0000-000000000001",
};

/** Heard the first lessons of two series («شرح كتاب التوحيد» only in the public data) and stopped in the next one. */
export const LISTENER: SeededPrincipal = { email: "listener@example.test", accountID: "a7000000-0000-0000-0000-000000000002" };
/** Asked for an ijazah already, so the name is locked (BR-A3). */
export const LOCKED_STUDENT: SeededPrincipal = { email: "locked@example.test", accountID: "a7000000-0000-0000-0000-000000000003" };
/** One of before, with two words for a name. `me.spec.ts` corrects it. */
export const SHORT_STUDENT: SeededPrincipal = { email: "short@example.test", accountID: "a7000000-0000-0000-0000-000000000004" };

/** The prototype's sample series and one standalone item, seeded beside the accounts. */
export const SEEDED_SERIES_ID = "5e000000-0000-0000-0000-000000000001";
export const SEEDED_ITEM_ID = "17e00000-0000-0000-0000-000000000001";
/** The series of the data set `youtube` that was imported from a playlist. */
export const IMPORTED_SERIES_ID = "5e000000-0000-0000-0000-000000000002";
/** In the same set: three of its four videos are missing, and the site asks what to do. */
export const HELD_SERIES_ID = "5e000000-0000-0000-0000-000000000003";
