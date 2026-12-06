import { expect, test, type Page } from "@playwright/test";
import { CONTACT_A_VIEWER, CONTACT_B, TENANT_A, TENANT_B, signIn, watchConsole } from "./fixtures";

// RDV2-WS-P04 web journey against the real stack (entry, Keycloak, Go API,
// workflow engine, worker and dispatcher). The model provider is the
// deterministic `mock`. Assertions report states and synthetic identifiers.

const followupsPath = "/api/v1/followups";

async function request(page: Page, minutes = "0", contact = CONTACT_A_VIEWER) {
  await page.getByTestId("contact-id").fill(contact);
  await page.getByTestId("followup-minutes").fill(minutes);
  const [resp] = await Promise.all([
    page.waitForResponse((r) => new URL(r.url()).pathname === followupsPath),
    page.getByTestId("followup-request").click(),
  ]);
  return resp;
}

async function awaitState(page: Page, state: string, timeout = 60_000) {
  await expect(page.getByTestId("execution-state")).toHaveText(state, { timeout });
}

test.describe("P04 follow-up journey", () => {
  test.setTimeout(120_000);

  test("request, immutable proposal, human approval and one follow-up", async ({ page }) => {
    const errors = watchConsole(page);
    await signIn(page, "tenant-a-operator");
    const resp = await request(page);
    expect(resp.status()).toBe(202);
    const accepted = (await resp.json()) as { executionId: string; statusUrl: string };
    expect(resp.headers()["location"]).toBe(accepted.statusUrl);
    await awaitState(page, "awaiting_approval");
    await expect(page.getByTestId("execution-id")).toHaveText(accepted.executionId);
    const expires = await page.getByTestId("approval-expires").textContent();
    await expect(page.getByTestId("proposal-content")).not.toBeEmpty();

    const [decision] = await Promise.all([
      page.waitForResponse((r) => r.url().endsWith("/decision")),
      page.getByTestId("approve").click(),
    ]);
    expect([200, 202]).toContain(decision.status());
    await awaitState(page, "succeeded");
    await expect(page.getByTestId("followup-id")).toHaveText(/^[0-9a-f-]{36}$/);
    await expect(page.getByTestId("approval-expires")).toHaveText(expires ?? "");
    expect(errors).toEqual([]);
  });

  test("rejection ends rejected with no follow-up", async ({ page }) => {
    await signIn(page, "tenant-a-operator");
    expect((await request(page)).status()).toBe(202);
    await awaitState(page, "awaiting_approval");
    await page.getByTestId("reject").click();
    await awaitState(page, "rejected");
    await expect(page.getByTestId("followup-id")).toHaveCount(0);
  });

  test("a lost response and a second click keep one execution", async ({ page }) => {
    await signIn(page, "tenant-a-operator");
    // The first request reaches the API; its response is lost on the way back.
    const bodies: string[] = [];
    let first: string | undefined;
    await page.route(
      (url) => url.pathname === followupsPath,
      async (route) => {
        bodies.push(route.request().postData() ?? "");
        if (first === undefined) {
          const r = await route.fetch();
          first = ((await r.json()) as { executionId: string }).executionId;
          return route.abort("connectionreset");
        }
        return route.fallback();
      },
    );
    await page.getByTestId("contact-id").fill(CONTACT_A_VIEWER);
    await page.getByTestId("followup-minutes").fill("0");
    await page.getByTestId("followup-request").click();
    await expect(page.getByTestId("followup-error")).toBeVisible();
    await page.getByTestId("followup-request").dblclick();
    await awaitState(page, "awaiting_approval");
    await expect(page.getByTestId("execution-id")).toHaveText(first ?? "missing");
    const ids = new Set(bodies.map((b) => (JSON.parse(b) as { requestId: string }).requestId));
    expect(ids.size).toBe(1);
  });

  test("a viewer cannot request and sees no decision controls", async ({ page }) => {
    await signIn(page, "tenant-a-viewer");
    const resp = await request(page);
    expect(resp.status()).toBe(403);
    await expect(page.getByTestId("followup-error")).toBeVisible();
    await expect(page.getByTestId("approve")).toHaveCount(0);
  });

  test("a tenant change discards a late execution response", async ({ page }) => {
    await signIn(page, "multi-tenant-operator");
    await page.getByLabel("Tenant").selectOption(TENANT_B);
    // Hold the first status read until the tenant has changed.
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    await page.route(
      (url) => url.pathname.startsWith("/api/v1/executions/"),
      async (route) => {
        const r = await route.fetch();
        await gate;
        await route.fulfill({ response: r }).catch(() => undefined);
      },
    );
    expect((await request(page, "0", CONTACT_B)).status()).toBe(202);
    await page.getByLabel("Tenant").selectOption(TENANT_A);
    release();
    await page.waitForTimeout(1500);
    await expect(page.getByTestId("execution-id")).toHaveCount(0);
    await expect(page.getByTestId("followup-panel")).toBeVisible();
  });
});
