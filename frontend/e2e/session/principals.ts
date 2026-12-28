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

/** With attempts of every state (`backend/cmd/e2e-seed/attempts_test.go`). In the public data the second exam is that of «شرح متن أبي شجاع». */
export const EXAMINED = {
  /** Passed the first exam with 12 of 15 at the second attempt; the second one not yet. */
  graded: { email: "graded@example.test", accountID: "a7000000-0000-0000-0000-000000000005" },
  /** Waits for the first exam to be graded; has no attempt left at the second. */
  waiting: { email: "waiting@example.test", accountID: "a7000000-0000-0000-0000-000000000006" },
  /** Was graded, and an admin took it back. */
  reopened: { email: "reopened@example.test", accountID: "a7000000-0000-0000-0000-000000000007" },
  /** Not passed, with two attempts left. */
  failed: { email: "failed@example.test", accountID: "a7000000-0000-0000-0000-000000000008" },
} satisfies Record<string, SeededPrincipal>;

/** A student who entered no exam yet, from 1 to 10; the ninth has two words for a name. Each belongs to one or two tests. */
export const examinee = (number: number): SeededPrincipal => ({
  email: `examinee-${number}@example.test`,
  accountID: `a7000000-0000-0000-0000-0000000000${10 + number}`,
});

/** The prototype's sample series and one standalone item, seeded beside the accounts. */
export const SEEDED_SERIES_ID = "5e000000-0000-0000-0000-000000000001";
export const SEEDED_ITEM_ID = "17e00000-0000-0000-0000-000000000001";
/** The series of the data set `youtube` that was imported from a playlist. */
export const IMPORTED_SERIES_ID = "5e000000-0000-0000-0000-000000000002";
/** In the same set: three of its four videos are missing, and the site asks what to do. */
export const HELD_SERIES_ID = "5e000000-0000-0000-0000-000000000003";
