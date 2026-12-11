import { execFileSync } from "node:child_process";
import { expect, test } from "@playwright/test";
import {
  CONTACT_A_VIEWER,
  CONTACT_B,
  captureTokens,
  oidcPath,
  readContact,
  signIn,
  tokenMarker,
} from "./fixtures";

// Scenarios driven by the local acceptance harness (make test-local-acceptance,
// ops/evidence/p06/suites.sh). They need inputs from
// the harness (controlled trace IDs, permission to stop services of the
// selected environment) and are skipped, never passed, without them.

const traceAllowed = process.env.WSLAB_E2E_TRACE_ALLOWED;
const traceDenied = process.env.WSLAB_E2E_TRACE_DENIED;

test("telemetry: allowed and denied reads carry controlled trace context", async ({ page }) => {
  test.skip(!traceAllowed || !traceDenied, "run through make test-local-acceptance");
  await signIn(page, "tenant-a-operator");
  // Add a known W3C traceparent to the next API read only (no baggage, no
  // identity claims), so the exported spans can be located afterwards.
  const withTrace = async (traceId: string, id: string) => {
    await page.route(`**/api/v1/contacts/${id}`, (route) =>
      route.continue({
        headers: { ...route.request().headers(), traceparent: `00-${traceId}-00f067aa0ba902b7-01` },
      }),
    );
    const r = await readContact(page, id);
    await page.unroute(`**/api/v1/contacts/${id}`);
    return r.status;
  };
  expect(await withTrace(traceAllowed!, CONTACT_A_VIEWER)).toBe(200);
  expect(await withTrace(traceDenied!, CONTACT_B)).toBe(404);
});

const compose = (...args: string[]) =>
  execFileSync("bash", ["ops/wslab.sh", "compose", ...args], {
    cwd: "../..",
    stdio: "pipe",
    timeout: 200_000,
  });

test("logout during an identity outage: the entry's logs never receive the hint", async ({
  page,
}) => {
  test.skip(process.env.WSLAB_E2E_OUTAGE !== "1", "run through make test-local-acceptance");
  test.setTimeout(240_000);
  const tokens = captureTokens(page);
  await signIn(page, "tenant-a-operator");
  const since = new Date(Date.now() - 1_000).toISOString();
  try {
    compose("stop", "keycloak");
    const [req] = await Promise.all([
      page.waitForRequest((r) => new URL(r.url()).pathname === oidcPath("logout")),
      page.getByTestId("logout").click(),
    ]);
    const res = await req.response();
    expect(req.method()).toBe("POST");
    expect(new URL(req.url()).search === "", "logout URL carries a query").toBe(true);
    // The real entry could not reach Keycloak (unresolvable or timed out).
    expect([502, 504]).toContain(res?.status());
    // Access and error logs of the real entry proxy, scanned in memory; only
    // counts are reported.
    const entryLog = compose("logs", "--no-color", "--since", since, "entry").toString();
    const all = await tokens.all();
    expect(all.length).toBeGreaterThan(0);
    expect(entryLog.includes(oidcPath("logout")), "logout request reached the entry").toBe(true);
    expect(/eyJ[A-Za-z0-9_-]{10,}\.eyJ/.test(entryLog), "JWT-shaped text in entry logs").toBe(
      false,
    );
    expect(all.filter((t) => entryLog.includes(tokenMarker(t))).length).toBe(0);
    expect(entryLog.includes("id_token_hint"), "hint parameter in entry logs").toBe(false);
  } finally {
    compose("up", "-d", "--wait", "--wait-timeout", "180", "keycloak");
  }
});

test("identity outage: cached keys keep working; a cold cache fails closed with 503 and recovers", async ({
  page,
}) => {
  test.skip(process.env.WSLAB_E2E_OUTAGE !== "1", "run through make test-local-acceptance");
  test.setTimeout(240_000);
  await signIn(page, "tenant-a-operator");
  expect((await readContact(page, CONTACT_A_VIEWER)).status).toBe(200); // keys now cached
  try {
    compose("stop", "keycloak");
    expect((await readContact(page, CONTACT_A_VIEWER)).status).toBe(200);
    compose("restart", "api"); // cold JWKS cache
    await expect
      .poll(async () => (await page.request.get("/health/ready")).status(), { timeout: 60_000 })
      .toBe(200);
    const cold = await readContact(page, CONTACT_A_VIEWER);
    expect(cold.status).toBe(503);
    expect(cold.body.code).toBe("identity_unavailable");
    expect(JSON.stringify(cold.body)).not.toContain("@");
    await expect(page.getByTestId("contact-name")).toHaveCount(0);
    await expect(page.getByTestId("contact-error")).toHaveText(
      "Identity service is unavailable. Try again shortly.",
    );
  } finally {
    compose("up", "-d", "--wait", "--wait-timeout", "180", "keycloak");
  }
  // Recovery after the minimum refresh interval, with the same token.
  await expect
    .poll(async () => (await readContact(page, CONTACT_A_VIEWER)).status, {
      timeout: 60_000,
      intervals: [5_000],
    })
    .toBe(200);
});
