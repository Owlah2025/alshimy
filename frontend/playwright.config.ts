import { defineConfig, devices } from "@playwright/test";
import { apiOrigin, frontendOrigin, runPort, API_PORT_ENV, FRONTEND_PORT_ENV, TELEGRAM_PORT_ENV, YOUTUBE_PORT_ENV } from "./src/lib/api/e2e-ports";

// Allocated once in the runner process and published through the environment, so worker
// processes re-evaluating this config reuse the same ports instead of allocating new ones.
// Nothing here may assume port 3000: a developer server on 3000 is unrelated to this run.
const externalDeployment = Boolean(process.env.ALSHIMY_E2E_EXTERNAL_ORIGIN);
const frontendPort = externalDeployment ? 0 : runPort(FRONTEND_PORT_ENV);
const apiPort = externalDeployment ? 0 : runPort(API_PORT_ENV);
if (!externalDeployment) runPort(YOUTUBE_PORT_ENV);
if (!externalDeployment) runPort(TELEGRAM_PORT_ENV);

/**
 * `ALSHIMY_E2E_FRONTEND_MODE=production` serves a production build (`next build` + `next start`)
 * instead of the development server, for measurements that describe the shipped site (Lighthouse).
 * The build forwards /api to the run's API (`ALSHIMY_PROXY_API`), as the compose stack's does.
 */
const productionFrontend = process.env.ALSHIMY_E2E_FRONTEND_MODE === "production";
const serveCommand = productionFrontend
  ? `npm run build && npm run start -- --port ${frontendPort} --hostname 127.0.0.1`
  : `npm run dev -- --port ${frontendPort} --hostname 127.0.0.1`;

/**
 * The four screenshot cells of SC-006 (T064): 390×844 and 1440×900, light and dark. Motion is
 * reduced and the clock is fixed in the spec, so two runs give the same bytes.
 */
const visualCells = [
  { name: "visual-390-light", viewport: { width: 390, height: 844 }, colorScheme: "light" as const },
  { name: "visual-390-dark", viewport: { width: 390, height: 844 }, colorScheme: "dark" as const },
  { name: "visual-1440-light", viewport: { width: 1440, height: 900 }, colorScheme: "light" as const },
  { name: "visual-1440-dark", viewport: { width: 1440, height: 900 }, colorScheme: "dark" as const },
];

export default defineConfig({
  testDir: "./e2e",
  // The layout baselines (T072): one file per page, width and theme, shared by the four visual
  // projects, e.g. e2e/visual/baselines/home-390-light.png.
  snapshotPathTemplate: "{testDir}/visual/baselines/{arg}{ext}",
  fullyParallel: false,
  /**
   * One worker, because this harness is single-tenant by construction: one seeded database per
   * run, created once in `globalSetup` and shared by every spec; one Go API and one Next server
   * bound to it; and process-global singletons at fixed paths (`LOCK_FILE_PATH`,
   * `RUN_STATE_FILE_PATH`, `API_BINARY_PATH`, `SEED_BINARY_PATH`), with `acquireEnvironmentLock`
   * throwing outright if a second run appears. Specs that change a seeded account's state would
   * make the failing set depend on execution order under concurrency.
   */
  workers: 1,
  /**
   * The development server compiles a page when it is first opened, and slower the longer it has
   * run: late in the whole suite that took 2 to 4 seconds here, and more than Playwright's own 5
   * seconds on a slow CI machine. What a test expects is unchanged; it only waits longer for it. A
   * production build has nothing to compile and keeps 5 seconds.
   */
  expect: { timeout: productionFrontend ? 5_000 : 15_000 },
  // Traces, screenshots and error contexts. Overridable so a CI job can keep each run's artifacts.
  outputDir: process.env.ALSHIMY_PLAYWRIGHT_OUTPUT_DIR || "test-results",
  globalSetup: externalDeployment ? undefined : "./e2e/global-setup.ts",
  globalTeardown: externalDeployment ? undefined : "./e2e/global-teardown.ts",
  reporter: [
    ["list"],
    ["html", { outputFolder: process.env.ALSHIMY_PLAYWRIGHT_HTML_DIR || "playwright-report", open: "never" }],
    // Machine-readable result, written only when a caller asks for one.
    ...(process.env.ALSHIMY_PLAYWRIGHT_JSON_FILE
      ? ([["json", { outputFile: process.env.ALSHIMY_PLAYWRIGHT_JSON_FILE }]] as const)
      : []),
  ],
  use: {
    baseURL: frontendOrigin(),
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    launchOptions: process.env.ALSHIMY_E2E_TLS_SPKI
      ? { args: [`--ignore-certificate-errors-spki-list=${process.env.ALSHIMY_E2E_TLS_SPKI}`] }
      : undefined,
  },
  projects: [
    {
      name: "chromium",
      use: { ...devices["Desktop Chrome"] },
      testIgnore: ["**/visual/**", "**/lighthouse/**", "**/public/**", "**/site-check/site.spec.ts", "**/rehearsal/**"],
    },
    {
      // The public pages, on the public data and the production build: `npm run test:e2e:public`.
      name: "public",
      testMatch: ["**/public/**/*.spec.ts", "**/site-check/site.spec.ts"],
      use: { ...devices["Desktop Chrome"] },
    },
    // One reading of a deployed site: `npm run site-check`. Without an address there is no such project.
    // The rehearsal of the server (`deploy/test/rehearsal.sh`) has an address too, signed by an authority it made up.
    ...(externalDeployment
      ? [
          { name: "site-check", testMatch: "**/site-check/site.spec.ts" },
          { name: "rehearsal", testMatch: "**/rehearsal/**/*.spec.ts", use: { ...devices["Desktop Chrome"], ignoreHTTPSErrors: true } },
        ]
      : []),
    ...visualCells.map((cell) => ({
      name: cell.name,
      testMatch: "**/visual/**/*.spec.ts",
      use: {
        ...devices["Desktop Chrome"],
        viewport: cell.viewport,
        deviceScaleFactor: 1,
        colorScheme: cell.colorScheme,
        // A part that is painted anew leaves another shade at the edges of what was painted before. Whole tiles do not.
        launchOptions: { args: ["--disable-partial-raster"] },
        // Written beside `colorScheme` it is ignored without a word.
        contextOptions: { reducedMotion: "reduce" as const },
        timezoneId: "Africa/Cairo",
        locale: "ar-EG",
      },
    })),
    {
      name: "lighthouse",
      testMatch: "**/lighthouse/**/*.spec.ts",
      use: { ...devices["Desktop Chrome"] },
    },
  ],
  webServer: externalDeployment
    ? undefined
    : {
        command: serveCommand,
        timeout: productionFrontend ? 300_000 : 120_000,
        // The API starts after this server, and most pages answer 500 without it. This one does not.
        url: `${frontendOrigin()}/auth/login`,
        // Never adopt a server this run did not start, on any port.
        reuseExistingServer: false,
        env: {
          ALSHIMY_API_ORIGIN: apiOrigin(),
          ALSHIMY_PROXY_API: productionFrontend ? "1" : "",
          PUBLIC_ORIGIN: frontendOrigin(),
          [FRONTEND_PORT_ENV]: String(frontendPort),
          [API_PORT_ENV]: String(apiPort),
        },
      },
});
