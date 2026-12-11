import { expect, test, type Page } from "@playwright/test";
import { submitLogin, watchConsole, type Persona } from "./fixtures";

// WSLAB-P04-CORRECTIONS F03: an execution requested through the real MCP
// client is opened by its ID in the browser, survives reload and
// logout/relogin with the same proposal and deadline, and is approved there;
// an operator of another tenant sees nothing. Driven by tests/mcp
// (TestMCPRequestApprovedInBrowser), which creates the request and passes its
// ID and expected deadline; skipped in a plain `make test-e2e`.

const id = process.env.WSLAB_OPEN_EXECUTION_ID ?? "";
const expires = process.env.WSLAB_OPEN_EXPECT_EXPIRES ?? "";

test.describe.configure({ mode: "serial" });
test.skip(!id, "driven by tests/mcp (make test-mcp)");
test.setTimeout(120_000);

/** Signs in from the home page; the SSO session may skip the login form. */
async function signInAs(page: Page, persona: Persona) {
  await page.goto("/");
  await page.getByTestId("login").click();
  const form = page.locator("#kc-form-login");
  await expect(form.or(page.getByTestId("subject"))).toBeVisible();
  if (await form.isVisible()) await submitLogin(page, persona);
  await page.waitForURL((u) => u.pathname === "/app" && u.hash === "");
  await expect(page.getByTestId("subject")).toHaveText(/^[0-9a-f-]{36}$/);
}

async function openExecution(page: Page) {
  await page.getByTestId("open-execution-id").fill(id);
  const [resp] = await Promise.all([
    page.waitForResponse((r) => new URL(r.url()).pathname === `/api/v1/executions/${id}`),
    page.getByTestId("open-execution").click(),
  ]);
  return resp.status();
}

async function expectSameProposal(page: Page, proposal: string | null) {
  await expect(page.getByTestId("execution-id")).toHaveText(id);
  await expect(page.getByTestId("execution-state")).toHaveText("awaiting_approval");
  await expect(page.getByTestId("approval-expires")).toHaveText(expires);
  if (proposal !== null) await expect(page.getByTestId("proposal-content")).toHaveText(proposal);
}

/** The reference stays out of the URL and of application storage. */
async function expectNotStored(page: Page) {
  expect(page.url()).not.toContain(id);
  const stored = await page.evaluate(() =>
    JSON.stringify([Object.entries(localStorage), Object.entries(sessionStorage)]),
  );
  expect(stored).not.toContain(id);
}

test("another tenant's operator opening the ID sees nothing", async ({ page }) => {
  await signInAs(page, "tenant-b-operator");
  expect(await openExecution(page)).toBe(404);
  await expect(page.getByTestId("followup-error")).toHaveText(
    "Execution not found or not available to you.",
  );
  await expect(page.getByTestId("execution-id")).toHaveCount(0);
  await expect(page.getByTestId("proposal-content")).toHaveCount(0);
  await expect(page.getByTestId("approve")).toHaveCount(0);
});

test("open, reload, relogin and approve the MCP-created request", async ({ page }) => {
  const errors = watchConsole(page);
  await signInAs(page, "tenant-a-operator");
  expect(await openExecution(page)).toBe(200);
  await expectSameProposal(page, null);
  const proposal = await page.getByTestId("proposal-content").textContent();
  await expectNotStored(page);

  // Reload: the in-memory session and the reference are gone.
  await page.reload();
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  await expect(page.getByTestId("execution-id")).toHaveCount(0);
  await signInAs(page, "tenant-a-operator");
  expect(await openExecution(page)).toBe(200);
  await expectSameProposal(page, proposal);

  // Logout and a new login reopen the same execution.
  await page.getByTestId("logout").click();
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  await expect(page.getByTestId("execution-id")).toHaveCount(0);
  await signInAs(page, "tenant-a-operator");
  expect(await openExecution(page)).toBe(200);
  await expectSameProposal(page, proposal);

  const [decision] = await Promise.all([
    page.waitForResponse((r) => r.url().endsWith(`/api/v1/executions/${id}/decision`)),
    page.getByTestId("approve").click(),
  ]);
  expect([200, 202]).toContain(decision.status());
  await expect(page.getByTestId("execution-state")).toHaveText("succeeded", { timeout: 60_000 });
  await expect(page.getByTestId("followup-id")).toHaveText(/^[0-9a-f-]{36}$/);
  await expect(page.getByTestId("approval-expires")).toHaveText(expires);
  await expectNotStored(page);
  expect(errors).toEqual([]);
});
