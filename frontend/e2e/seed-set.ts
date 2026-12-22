/**
 * The two data sets of the e2e runs (spec 003, research R15). A run has one of them.
 *
 * `base` is 002's: its tests, the accepted admin pictures, and the public pages while they are empty.
 * `public` (`ALSHIMY_E2E_SEED=public`) is the prototype's content with files that play, for the tests
 * and pictures of the public pages.
 */
export type SeedSet = "base" | "public";

export const SEED_SET_ENV = "ALSHIMY_E2E_SEED";

/** The set of this run. A value it does not know stops the run instead of testing the wrong data. */
export function seedSet(value: string | undefined = process.env[SEED_SET_ENV]): SeedSet {
  if (!value) return "base";
  if (value === "public") return "public";
  throw new Error(`${SEED_SET_ENV}="${value}" is not a data set. Leave it empty or use "public".`);
}
