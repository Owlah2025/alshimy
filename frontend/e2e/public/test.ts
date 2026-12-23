import { test as base } from "@playwright/test";
import { seedSet } from "../seed-set";

/**
 * The `test` of every spec in this folder. It stops without the public data, and without the production
 * build: the development server renders every page on each request, so it cannot show a page that is
 * wrongly served from a stored copy (spec 003, research R3 and R15).
 */
export const test = base.extend<object, { publicRun: void }>({
  publicRun: [
    async ({}, use) => {
      if (seedSet() !== "public" || process.env.ALSHIMY_E2E_FRONTEND_MODE !== "production") {
        throw new Error("The tests of the public pages need the public data and the production build: npm run test:e2e:public");
      }
      await use();
    },
    { scope: "worker", auto: true },
  ],
});

export { expect } from "@playwright/test";
