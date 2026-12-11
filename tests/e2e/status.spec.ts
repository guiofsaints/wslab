import { readFileSync } from "node:fs";
import { expect, test, type Request, type Response } from "@playwright/test";

// Expected identity comes from the build record that produced the running
// images; the page must show exactly that, read through the generated client.
function buildRecord(): (key: string) => string {
  const file = process.env.WSLAB_BUILD_ENV;
  if (!file) throw new Error("WSLAB_BUILD_ENV not set: run through `make test-e2e ENV=<id>`");
  const record = new Map(
    readFileSync(file, "utf8")
      .split("\n")
      .filter((l) => l.includes("="))
      .map((l) => [l.slice(0, l.indexOf("=")), l.slice(l.indexOf("=") + 1)] as const),
  );
  return (key) => {
    const value = record.get(key);
    if (value === undefined) throw new Error(`${key} missing from ${file}`);
    return value;
  };
}

const expectReason = process.env.WSLAB_E2E_EXPECT_REASON; // e.g. database_unavailable
// `local` for Compose stacks; `gke` for a cloud environment (WSLAB-P08).
const runtimeTarget = process.env.WSLAB_RUNTIME_TARGET ?? "local";
const screenshotPath = process.env.WSLAB_E2E_SCREENSHOT;

test("status page shows environment and release identity over trusted HTTPS", async ({
  page,
  baseURL,
}) => {
  const build = buildRecord();
  const envId = process.env.WSLAB_ENV_ID ?? "";
  const origin = new URL(baseURL ?? "").origin;
  const consoleErrors: string[] = [];
  const failed: string[] = [];
  const foreign: string[] = [];
  const apiCalls: { url: string; status: number; contentType: string }[] = [];

  page.on("console", (m) => {
    if (m.type() !== "error") return;
    // In the degraded scenario the browser logs the expected 503 itself.
    if (expectReason && m.text().includes("503")) return;
    consoleErrors.push(m.text());
  });
  page.on("requestfailed", (r: Request) => failed.push(`${r.url()} ${r.failure()?.errorText}`));
  page.on("request", (r: Request) => {
    if (new URL(r.url()).origin !== origin) foreign.push(r.url());
  });
  page.on("response", (r: Response) => {
    const path = new URL(r.url()).pathname;
    if (path === "/version" || path === "/health/ready") {
      apiCalls.push({
        url: path,
        status: r.status(),
        contentType: r.headers()["content-type"] ?? "",
      });
    } else if (r.status() >= 400) {
      failed.push(`${r.url()} ${r.status()}`);
    }
  });

  const response = await page.goto("/");
  expect(response?.status()).toBe(200);
  // A trusted page load: the browser established TLS without any override.
  const security = await response?.securityDetails();
  // Locally the issuer is the project-local CA (mkcert leaves the subject CN
  // empty and puts names in SANs). A cloud environment (WSLAB-P08) serves
  // the study's publicly trusted certificate, never the local CA.
  if (runtimeTarget === "local") expect(security?.issuer ?? "").toContain("mkcert");
  else expect(security?.issuer ?? "").not.toMatch(/^$|mkcert/);
  expect(security?.protocol ?? "").toMatch(/^TLS 1\.[23]$/);

  // Runtime and build identity sit behind the footer's "System info" dialog.
  await page.getByRole("button", { name: "System info" }).click();
  await expect(page.getByRole("dialog", { name: "System info" })).toBeVisible();

  const readiness = page.getByTestId("readiness");
  if (expectReason) {
    await expect(readiness.locator("[data-state]")).toHaveAttribute("data-state", "degraded");
    await expect(readiness).toContainText(expectReason);
  } else {
    await expect(readiness.locator("[data-state]")).toHaveAttribute("data-state", "ready");
  }
  // The lifecycle kind (WSLAB-P06: local, preview, staging or main).
  const envKind = process.env.WSLAB_ENV_KIND ?? "local";
  await expect(page.getByTestId("environment")).toHaveText(`${envId} (${envKind})`);
  await expect(page.getByTestId("runtime-target")).toHaveText(runtimeTarget);
  await expect(page.getByTestId("release")).toHaveText(build("WSLAB_RELEASE_ID"));
  await expect(page.getByTestId("source-digest")).toHaveText(build("WSLAB_SOURCE_CONTENT_DIGEST"));
  await expect(page.getByTestId("source")).toContainText(build("WSLAB_SOURCE_STATE"));
  const revision = build("WSLAB_SOURCE_REVISION");
  if (revision) await expect(page.getByTestId("source")).toContainText(revision);
  await expect(page.getByTestId("contract-version")).toHaveText("0.4.0");

  // The browser itself called the Go API through the entry (same origin).
  const version = apiCalls.find((c) => c.url === "/version");
  const ready = apiCalls.find((c) => c.url === "/health/ready");
  expect(version?.status).toBe(200);
  expect(version?.contentType).toContain("application/json");
  expect(ready?.status).toBe(expectReason ? 503 : 200);
  if (expectReason) expect(ready?.contentType).toContain("application/problem+json");

  // Refresh re-runs both calls without a page reload.
  const before = apiCalls.length;
  await page.getByRole("button", { name: "Refresh status" }).click();
  await expect.poll(() => apiCalls.length).toBeGreaterThanOrEqual(before + 2);

  // Static assets loaded (styles applied) and nothing failed or left the origin.
  const stylesheets = await page.evaluate(() => document.styleSheets.length);
  expect(stylesheets).toBeGreaterThan(0);
  expect(failed).toEqual([]);
  expect(foreign).toEqual([]);
  expect(consoleErrors).toEqual([]);

  if (screenshotPath) await page.screenshot({ path: screenshotPath, fullPage: true });
});

test("browser enforces certificate validation (negative control)", async ({ page, baseURL }) => {
  // A name one label below the entry's host still reaches the same entry
  // (*.localhost resolves to loopback in Chrome; the study zone has a
  // wildcard record), but no certificate names it: the local leaf names
  // localhost and the study's wildcard covers one label only. With
  // ignoreHTTPSErrors=false the navigation must fail; this shows the passing
  // test above relied on real trust.
  const url = new URL(baseURL ?? "");
  url.hostname = `wslab-not-in-san.${url.hostname}`;
  await expect(page.goto(url.toString())).rejects.toThrow(/ERR_CERT_COMMON_NAME_INVALID/);
});
