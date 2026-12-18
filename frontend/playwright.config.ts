import { defineConfig, devices } from "@playwright/test";
import { apiOrigin, frontendOrigin, runPort, API_PORT_ENV, FRONTEND_PORT_ENV } from "./src/lib/api/e2e-ports";

// Allocated once in the runner process and published through the environment, so worker
// processes re-evaluating this config reuse the same ports instead of allocating new ones.
// Nothing here may assume port 3000: a developer server on 3000 is unrelated to this run.
const externalDeployment = Boolean(process.env.ALSHIMY_E2E_EXTERNAL_ORIGIN);
const frontendPort = externalDeployment ? 0 : runPort(FRONTEND_PORT_ENV);
const apiPort = externalDeployment ? 0 : runPort(API_PORT_ENV);

export default defineConfig({
  testDir: "./e2e",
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
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: externalDeployment
    ? undefined
    : {
        command: `npm run dev -- --port ${frontendPort} --hostname 127.0.0.1`,
        url: frontendOrigin(),
        // Never adopt a server this run did not start, on any port.
        reuseExistingServer: false,
        env: {
          ALSHIMY_API_ORIGIN: apiOrigin(),
          PUBLIC_ORIGIN: frontendOrigin(),
          [FRONTEND_PORT_ENV]: String(frontendPort),
          [API_PORT_ENV]: String(apiPort),
        },
      },
});
