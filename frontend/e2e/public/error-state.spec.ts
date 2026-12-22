import { spawn, type ChildProcess } from "node:child_process";
import net from "node:net";
import path from "node:path";
import { NAWAWI } from "./pages";
import { expect, test } from "./test";

/**
 * US1, US2 — a page whose content could not be read (D4, research R4): status 500 and the error state
 * inside the site, with a retry. The same build is served a second time here, asking an API that is not
 * there.
 */
const root = path.join(__dirname, "..", "..");
let server: ChildProcess;
let origin: string;

test.beforeAll(async () => {
  const port = await new Promise<number>((resolve, reject) => {
    const probe = net.createServer().on("error", reject);
    probe.listen(0, "127.0.0.1", () => {
      const { port: free } = probe.address() as net.AddressInfo;
      probe.close(() => resolve(free));
    });
  });
  origin = `http://127.0.0.1:${port}`;
  server = spawn(process.execPath, [path.join(root, "node_modules", "next", "dist", "bin", "next"), "start", "--port", String(port), "--hostname", "127.0.0.1"], {
    cwd: root,
    // Port 9 answers nobody.
    env: { ...process.env, ALSHIMY_API_ORIGIN: "http://127.0.0.1:9", PUBLIC_ORIGIN: origin },
    stdio: "ignore",
  });
  await expect
    .poll(() => fetch(`${origin}/auth/login`).then((answer) => answer.status, () => 0), { timeout: 30_000 })
    .toBe(200);
});

test.afterAll(() => {
  server?.kill();
});

const addresses = ["/series", `/series/${NAWAWI.slug}`, `/series/${NAWAWI.slug}/3`];

test("says so inside the site, and offers a retry", async ({ page }) => {
  for (const address of addresses) {
    expect((await page.goto(origin + address))?.status(), address).toBe(500);
    await expect(page.getByTestId("public-error")).toContainText("مقدرناش نفتح الصفحة");
    await expect(page.getByTestId("desktop-header")).toBeVisible();
    await expect(page.getByRole("contentinfo")).toBeVisible();
  }
  await page.getByRole("button", { name: "حاول تاني" }).click();
  await expect(page.getByTestId("public-error")).toBeVisible();
});

// The known limit of research R4: without JavaScript the page is empty, and its status is right.
test("answers 500 without JavaScript too", async ({ request }) => {
  for (const address of addresses) expect((await request.get(origin + address)).status(), address).toBe(500);
});
