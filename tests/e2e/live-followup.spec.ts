import { expect, test } from "@playwright/test";
import { CONTACT_A_VIEWER, signIn, watchConsole } from "./fixtures";

// RDV2-WS-P08 P08-C33/C36: the one bounded live execution on main (owner
// decision D3). Only `ops/gcp/remote-journeys.sh main live` selects this
// file and sets RDV2_E2E_MODEL_MODE=vertex, so no other run can cause a paid
// model call. One execution and no retry (the config keeps retries at 0):
// the durable budget bounds it to three model calls of at most 512 output
// tokens each. The model only proposes; the operator approves.

test.skip(
  process.env.RDV2_E2E_MODEL_MODE !== "vertex",
  "the live model run is selected only by remote-journeys.sh main live",
);

test("one live follow-up: model proposal, human approval, one effect, provider-reported usage", async ({
  page,
}) => {
  test.setTimeout(240_000);
  const errors = watchConsole(page);
  await signIn(page, "tenant-a-operator");
  await page.getByTestId("contact-id").fill(CONTACT_A_VIEWER);
  await page.getByTestId("followup-minutes").fill("0");
  const [resp] = await Promise.all([
    page.waitForResponse((r) => new URL(r.url()).pathname === "/api/v1/followups"),
    page.getByTestId("followup-request").click(),
  ]);
  expect(resp.status()).toBe(202);
  const { executionId } = (await resp.json()) as { executionId: string };
  console.log(`live execution ${executionId}`);

  // A provider failure ends the execution instead of waiting for approval.
  const state = page.getByTestId("execution-state");
  await expect(state).toHaveText(/^(awaiting_approval|failed|expired|rejected|succeeded)$/, {
    timeout: 150_000,
  });
  await expect(state).toHaveText("awaiting_approval");
  await expect(page.getByTestId("proposal-content")).not.toBeEmpty();
  await expect(page.getByTestId("usage-mode")).toHaveText("vertex");

  const [decision] = await Promise.all([
    page.waitForResponse((r) => r.url().endsWith("/decision")),
    page.getByTestId("approve").click(),
  ]);
  expect([200, 202]).toContain(decision.status());
  await expect(state).toHaveText("succeeded", { timeout: 60_000 });
  await expect(page.getByTestId("followup-id")).toHaveText(/^[0-9a-f-]{36}$/);

  const attempts = page.getByTestId("usage-attempts");
  await expect(attempts).toContainText("model #1 · succeeded");
  await expect(attempts).toContainText("provider_reported: in");
  await expect(page.getByTestId("usage-cost")).not.toContainText("not applicable");
  console.log(`live usage: ${(await attempts.textContent()) ?? ""}`);
  console.log(`live cost: ${(await page.getByTestId("usage-cost").textContent()) ?? ""}`);
  expect(errors).toEqual([]);
});
