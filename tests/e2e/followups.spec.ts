import { expect, test, type Page } from "@playwright/test";
import {
  CONTACT_A_OTHER,
  CONTACT_A_VIEWER,
  CONTACT_B,
  TENANT_A,
  TENANT_B,
  signIn,
  watchConsole,
} from "./fixtures";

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
    // P05: usage from the ledger; deterministic usage is never priced.
    await expect(page.getByTestId("usage-mode")).toHaveText("mock");
    await expect(page.getByTestId("usage-cost")).toContainText("not applicable");
    await expect(page.getByTestId("usage-attempts")).toContainText("model #1 · succeeded");
    await expect(page.getByTestId("usage-attempts")).toContainText("synthetic: in");
    expect(errors).toEqual([]);
  });

  test("usage is shown only with usage:read; the viewer sees the execution without it", async ({
    browser,
  }) => {
    const operator = await browser.newPage();
    await signIn(operator, "tenant-a-operator");
    const resp = await request(operator);
    const { executionId } = (await resp.json()) as { executionId: string };
    await awaitState(operator, "awaiting_approval");
    await expect(operator.getByTestId("usage-mode")).toHaveText("mock");
    const viewer = await browser.newPage();
    await signIn(viewer, "tenant-a-viewer");
    const [usage] = await Promise.all([
      viewer.waitForResponse((r) => new URL(r.url()).pathname === "/api/v1/usage"),
      (async () => {
        await viewer.getByTestId("open-execution-id").fill(executionId);
        await viewer.getByTestId("open-execution").click();
      })(),
    ]);
    expect(usage.status()).toBe(403);
    await expect(viewer.getByTestId("execution-id")).toHaveText(executionId);
    await expect(viewer.getByTestId("usage-unavailable")).toBeVisible();
    await expect(viewer.getByTestId("usage-mode")).toHaveCount(0);
    await operator.getByTestId("reject").click();
    await awaitState(operator, "rejected");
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

  // RDV2-WS-P04-CORRECTIONS F04: an idempotent resend after the first 202
  // keeps observing the same execution through approval, and resending a
  // terminal execution keeps its result.
  test("a resend after the first 202 keeps observing through approval", async ({ page }) => {
    const errors = watchConsole(page);
    await signIn(page, "tenant-a-operator");
    const first = await request(page);
    expect(first.status()).toBe(202);
    const id = ((await first.json()) as { executionId: string }).executionId;
    await awaitState(page, "awaiting_approval");
    const expires = await page.getByTestId("approval-expires").textContent();

    const again = await request(page);
    expect(again.status()).toBe(202);
    expect(((await again.json()) as { executionId: string }).executionId).toBe(id);
    await expect(page.getByTestId("execution-id")).toHaveText(id);
    await page.getByTestId("approve").click();
    await awaitState(page, "succeeded");
    const followup = await page.getByTestId("followup-id").textContent();
    await expect(page.getByTestId("approval-expires")).toHaveText(expires ?? "");

    const terminal = await request(page);
    expect(terminal.status()).toBe(202);
    expect(((await terminal.json()) as { executionId: string }).executionId).toBe(id);
    await page.waitForTimeout(1500);
    await expect(page.getByTestId("execution-state")).toHaveText("succeeded");
    await expect(page.getByTestId("followup-id")).toHaveText(followup ?? "missing");
    expect(errors).toEqual([]);
  });

  // RDV2-WS-P04-CORRECTIONS F05: a changed contact is a new intended command
  // with its own request key.
  test("changing only the contact sends a new request key", async ({ page }) => {
    await signIn(page, "tenant-a-operator");
    const bodies: { contactId: string; requestId: string; dueAt: string }[] = [];
    page.on("request", (r) => {
      if (new URL(r.url()).pathname === followupsPath && r.method() === "POST")
        bodies.push(JSON.parse(r.postData() ?? "{}") as (typeof bodies)[number]);
    });
    const a = await request(page, "5", CONTACT_A_VIEWER);
    const b = await request(page, "5", CONTACT_A_OTHER);
    expect([a.status(), b.status()]).toEqual([202, 202]);
    const [idA, idB] = await Promise.all(
      [a, b].map(async (r) => ((await r.json()) as { executionId: string }).executionId),
    );
    expect(idA).not.toBe(idB);
    expect(bodies.map((x) => x.contactId)).toEqual([CONTACT_A_VIEWER, CONTACT_A_OTHER]);
    expect(new Set(bodies.map((x) => x.requestId)).size).toBe(2);
    await expect(page.getByTestId("execution-id")).toHaveText(idB ?? "missing");
  });

  test("an invalid or unknown execution ID shows nothing private", async ({ page }) => {
    await signIn(page, "tenant-a-operator");
    await page.getByTestId("open-execution-id").fill("not-a-uuid");
    await page.getByTestId("open-execution").click();
    await expect(page.getByTestId("followup-error")).toHaveText("Enter an execution ID (UUID).");
    const unknown = "00000000-0000-4000-8000-000000000000";
    await page.getByTestId("open-execution-id").fill(unknown);
    const [resp] = await Promise.all([
      page.waitForResponse((r) => new URL(r.url()).pathname === `/api/v1/executions/${unknown}`),
      page.getByTestId("open-execution").click(),
    ]);
    expect(resp.status()).toBe(404);
    await expect(page.getByTestId("followup-error")).toHaveText(
      "Execution not found or not available to you.",
    );
    await expect(page.getByTestId("execution-id")).toHaveCount(0);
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

  test("logout discards a late execution response", async ({ page }) => {
    await signIn(page, "tenant-a-operator");
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    let held = false;
    await page.route(
      (url) => url.pathname.startsWith("/api/v1/executions/"),
      async (route) => {
        const r = await route.fetch();
        held = true;
        await gate;
        await route.fulfill({ response: r }).catch(() => undefined);
      },
    );
    const resp = await request(page);
    expect(resp.status()).toBe(202);
    const { executionId } = (await resp.json()) as { executionId: string };
    await expect.poll(() => held).toBe(true);
    await page.getByTestId("logout").click();
    await expect(page.getByTestId("auth-anonymous")).toBeVisible();
    // The held status read completes after logout; nothing of the previous
    // session's execution may reach the page.
    release();
    await page.waitForTimeout(1500);
    await expect(page.getByTestId("execution-id")).toHaveCount(0);
    await expect(page.getByTestId("proposal-content")).toHaveCount(0);
    expect(await page.content()).not.toContain(executionId);
  });
});
