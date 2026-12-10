import { randomBytes } from "node:crypto";
import { expect, test } from "@playwright/test";
import { CONTACT_A_VIEWER, signIn, watchConsole } from "./fixtures";

// RDV2-WS-P08 P08-C38: a telemetry fault scoped to one request. The browser
// sends every API call of this journey with an unsampled W3C trace context,
// so the API honors it and exports no request trace; the durable audit,
// usage and effect of the execution must not depend on that. The run prints
// the execution and trace IDs; the telemetry harness
// (artifacts/evidence/v0.1.0/RDV2-WS-P08/harness/obs.sh) then shows the
// trace absent from Tempo and the durable record complete. Selected only
// with RDV2_E2E_UNSAMPLED=1 (the deterministic mock model, no paid call).

test.skip(
  process.env.RDV2_E2E_UNSAMPLED !== "1",
  "the unsampled journey runs only for the telemetry evidence",
);

test("unsampled follow-up: durable audit and usage without an exported request trace", async ({
  page,
}) => {
  test.setTimeout(180_000);
  const errors = watchConsole(page);
  const traceId = randomBytes(16).toString("hex");
  await page.route("**/api/v1/**", async (route) => {
    const traceparent = `00-${traceId}-${randomBytes(8).toString("hex")}-00`;
    await route.continue({ headers: { ...route.request().headers(), traceparent } });
  });
  await signIn(page, "tenant-a-operator");
  await page.getByTestId("contact-id").fill(CONTACT_A_VIEWER);
  await page.getByTestId("followup-minutes").fill("0");
  const [resp] = await Promise.all([
    page.waitForResponse((r) => new URL(r.url()).pathname === "/api/v1/followups"),
    page.getByTestId("followup-request").click(),
  ]);
  expect(resp.status()).toBe(202);
  const { executionId } = (await resp.json()) as { executionId: string };
  console.log(`unsampled execution ${executionId} trace ${traceId}`);

  const state = page.getByTestId("execution-state");
  await expect(state).toHaveText("awaiting_approval", { timeout: 90_000 });
  const [decision] = await Promise.all([
    page.waitForResponse((r) => r.url().endsWith("/decision")),
    page.getByTestId("approve").click(),
  ]);
  expect([200, 202]).toContain(decision.status());
  await expect(state).toHaveText("succeeded", { timeout: 60_000 });
  await expect(page.getByTestId("usage-attempts")).toContainText("model #1 · succeeded");
  expect(errors).toEqual([]);
});
