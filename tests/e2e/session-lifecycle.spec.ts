import { expect, test, type Page, type Request } from "@playwright/test";
import {
  CONTACT_A_OTHER,
  CONTACT_A_VIEWER,
  CONTACT_B,
  ORIGIN,
  TENANT_A,
  TENANT_B,
  captureTokens,
  envId,
  leftoverLogoutForms,
  oidcPath,
  pageHoldsJwt,
  readContact,
  signIn,
  tokensInHeap,
  watchConsole,
} from "./fixtures";

// WSLAB-P02-A browser lifecycle regressions (F01 logout, F02 late refresh,
// F03 profile/contact sequencing) against the real stack: Keycloak through
// the TLS entry, the Go API and the production web image. Assertions report
// booleans, counts and synthetic identifiers only; token values never reach
// test output.

/** Holds matching responses: the real request runs, delivery waits for release(). */
async function hold(page: Page, matches: (r: Request) => boolean) {
  let release!: () => void;
  let arrived!: () => void;
  const gate = new Promise<void>((r) => (release = r));
  const seen = new Promise<void>((r) => (arrived = r));
  await page.route(
    (url) => url.protocol === "https:",
    async (route) => {
      if (!matches(route.request())) return route.fallback();
      const response = await route.fetch();
      arrived();
      await gate;
      // The document may have navigated away meanwhile; nothing to deliver then.
      await route.fulfill({ response }).catch(() => undefined);
    },
  );
  return { seen, release };
}

const isPath = (path: string) => (r: Request) => new URL(r.url()).pathname === path;
const isRefresh = (r: Request) =>
  isPath(oidcPath("token"))(r) && (r.postData() ?? "").includes("grant_type=refresh_token");

/**
 * Remote logout that leaves the page in place: a 204 answer (no navigation)
 * or a request that fails without committing an error page.
 */
async function interceptLogout(page: Page, mode: "204" | "abort") {
  await page.route(
    (url) => url.pathname === oidcPath("logout"),
    (route) => (mode === "204" ? route.fulfill({ status: 204 }) : route.abort("aborted")),
  );
}

async function expectSignedOutWithoutTokens(page: Page, tokens: string[]) {
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  await expect(page.getByTestId("subject")).toHaveCount(0);
  await expect(page.getByTestId("contact-name")).toHaveCount(0);
  expect(await leftoverLogoutForms(page), "logout form or hint field left in the document").toBe(0);
  expect(await pageHoldsJwt(page), "JWT text in the document or application storage").toBe(false);
  expect(tokens.length).toBeGreaterThan(0);
  expect(await tokensInHeap(page, tokens), "retired tokens reachable in the page heap").toBe(0);
}

// --------------------------------------------------------------------- F01

test("F01 logout posts the hint in the body only and ends the SSO session", async ({ page }) => {
  const errors = watchConsole(page);
  await signIn(page, "tenant-a-operator");
  const [req] = await Promise.all([
    page.waitForRequest(isPath(oidcPath("logout"))),
    page.getByTestId("logout").click(),
  ]);
  expect(req.method()).toBe("POST");
  expect(new URL(req.url()).search === "", "logout URL carries a query").toBe(true);
  const body = new URLSearchParams(req.postData() ?? "");
  expect([...body.keys()].sort()).toEqual([
    "client_id",
    "id_token_hint",
    "post_logout_redirect_uri",
  ]);
  expect(body.get("client_id")).toBe(`wslab-web-${envId()}`);
  expect(body.get("post_logout_redirect_uri")).toBe(`${ORIGIN}/`);
  expect(/^eyJ[\w-]+\.eyJ[\w-]+\.[\w-]+$/.test(body.get("id_token_hint") ?? ""), "hint shape").toBe(
    true,
  );
  await page.waitForURL((u) => u.pathname === "/" && u.search === "");
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  // The SSO session ended at Keycloak: signing in asks for credentials again.
  await page.getByTestId("login").click();
  await expect(page.locator("#kc-form-login")).toBeVisible();
  expect(errors).toEqual([]);
});

for (const mode of ["204", "abort"] as const) {
  test(`F01 remote logout ${mode === "204" ? "answered 204" : "failing"}: the retained page is clean`, async ({
    page,
  }) => {
    const tokens = captureTokens(page);
    await signIn(page, "tenant-a-operator");
    await expect(page.getByTestId("tenant")).toHaveText(TENANT_A);
    expect((await readContact(page, CONTACT_A_VIEWER)).status).toBe(200);
    await interceptLogout(page, mode);
    let authorizedAfterLogout = 0;
    await Promise.all([
      page.waitForRequest(isPath(oidcPath("logout"))),
      page.getByTestId("logout").click(),
    ]);
    page.on("request", (r) => {
      if (r.headers()["authorization"]) authorizedAfterLogout += 1;
    });
    await page.waitForTimeout(500); // let a 204 or a failed navigation settle
    // Sign-in lands on /app, and a sign-out shows the public entry in place
    // there instead of navigating away while the logout request may still be
    // leaving the page.
    expect(page.url()).toBe(`${ORIGIN}/app`);
    await expectSignedOutWithoutTokens(page, await tokens.all());
    expect(authorizedAfterLogout).toBe(0);
  });
}

// --------------------------------------------------------------------- F02

test("F02 a refresh released after logout cannot reinstall tokens", async ({ page }) => {
  await page.clock.install({ time: Date.now() });
  const tokens = captureTokens(page);
  await signIn(page, "tenant-a-operator");
  await expect(page.getByTestId("tenant")).toHaveText(TENANT_A);
  const refresh = await hold(page, isRefresh);
  await interceptLogout(page, "204");
  // Access tokens live 300 s: the next protected call refreshes first.
  await page.clock.fastForward(290_000);
  await page.getByTestId("contact-id").fill(CONTACT_A_VIEWER);
  await page.getByTestId("read-contact").click();
  await refresh.seen; // Keycloak answered; the page has not received it yet
  await page.getByTestId("logout").click();
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  let authorizedAfterLogout = 0;
  page.on("request", (r) => {
    if (r.headers()["authorization"]) authorizedAfterLogout += 1;
  });
  const delivered = page.waitForResponse((r) => isRefresh(r.request()));
  refresh.release();
  await delivered;
  await page.waitForTimeout(500); // the adapter installs the late tokens now
  const all = await tokens.all();
  expect(all.length, "initial and refreshed tokens captured").toBeGreaterThanOrEqual(6);
  await expectSignedOutWithoutTokens(page, all);
  expect(authorizedAfterLogout).toBe(0);
});

test("F02 a held refresh of the old page cannot disturb a new login", async ({ page }) => {
  await page.clock.install({ time: Date.now() });
  await signIn(page, "tenant-a-operator");
  await expect(page.getByTestId("tenant")).toHaveText(TENANT_A);
  const refresh = await hold(page, isRefresh);
  await interceptLogout(page, "204");
  await page.clock.fastForward(290_000);
  await page.getByTestId("contact-id").fill(CONTACT_A_VIEWER);
  await page.getByTestId("read-contact").click();
  await refresh.seen;
  await page.getByTestId("logout").click();
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  await page.unroute((url) => url.pathname === oidcPath("logout"));
  // New login: a full navigation through Keycloak (SSO still active there
  // because the remote logout was intercepted) creates a new document.
  await page.getByTestId("login").click();
  await page.waitForURL((u) => u.pathname === "/app" && u.hash === "");
  await expect(page.getByTestId("subject")).toHaveText(/^[0-9a-f-]{36}$/);
  refresh.release(); // the old document is gone; its result has nowhere to land
  await expect(page.getByTestId("tenant")).toHaveText(TENANT_A);
  const res = await readContact(page, CONTACT_A_VIEWER);
  expect(res.status).toBe(200);
  await expect(page.getByTestId("contact-name")).toBeVisible();
});

// --------------------------------------------------------------------- F03

test("F03 editing the contact field while /me is pending keeps the profile", async ({ page }) => {
  const me = await hold(page, isPath("/api/v1/me"));
  await signIn(page, "tenant-a-operator");
  await me.seen;
  await page.getByTestId("contact-id").fill(CONTACT_A_OTHER);
  me.release();
  await expect(page.getByTestId("tenant")).toHaveText(TENANT_A);
  await expect(page.getByTestId("actions")).toContainText("contacts:read-sensitive");
  const res = await readContact(page, CONTACT_A_OTHER);
  expect(res.status).toBe(200);
});

test("F03 reading waits for the profile, then works", async ({ page }) => {
  const me = await hold(page, isPath("/api/v1/me"));
  let contactCalls = 0;
  page.on("request", (r) => {
    if (new URL(r.url()).pathname.startsWith("/api/v1/contacts/")) contactCalls += 1;
  });
  await signIn(page, "tenant-a-operator");
  await me.seen;
  await page.getByTestId("contact-id").fill(CONTACT_A_VIEWER);
  await expect(page.getByTestId("read-contact")).toBeDisabled();
  await page.getByTestId("contact-id").press("Enter"); // submitting is a no-op while pending
  expect(contactCalls).toBe(0);
  me.release();
  await expect(page.getByTestId("tenant")).toHaveText(TENANT_A);
  await expect(page.getByTestId("read-contact")).toBeEnabled();
  expect((await readContact(page, CONTACT_A_VIEWER)).status).toBe(200);
});

test("F03 multi-membership: the tenant selector becomes usable after an early edit", async ({
  page,
}) => {
  const me = await hold(page, isPath("/api/v1/me"));
  await signIn(page, "multi-tenant-operator");
  await me.seen;
  await page.getByTestId("contact-id").fill(CONTACT_B);
  me.release();
  const select = page.getByLabel("Tenant");
  await expect(select).toBeVisible();
  await expect(select.locator("option")).toHaveCount(3); // placeholder + two memberships
  // Without a selection the Go API asks for one (it never guesses a tenant).
  const unselected = await readContact(page, CONTACT_B);
  expect(unselected.status).toBe(400);
  expect(unselected.body.code).toBe("tenant_selection_required");
  await select.selectOption(TENANT_B);
  await expect(page.getByTestId("actions")).toContainText("contacts:read-sensitive");
  const inB = await readContact(page, CONTACT_B);
  expect(inB.status).toBe(200);
  expect(typeof inB.body.email).toBe("string");
  await select.selectOption(TENANT_A);
  // Badges render without separators; the P04 grant set adds executions:read.
  await expect(page.getByTestId("actions")).toHaveText("contacts:readexecutions:read");
  const inA = await readContact(page, CONTACT_A_VIEWER);
  expect(inA.status).toBe(200);
  expect(Object.keys(inA.body).sort()).toEqual(["contactId", "displayName"]);
});

test("F03 a contact response held across a tenant change is never shown", async ({ page }) => {
  await signIn(page, "multi-tenant-operator");
  const select = page.getByLabel("Tenant");
  await select.selectOption(TENANT_A);
  const contact = await hold(page, isPath(`/api/v1/contacts/${CONTACT_A_VIEWER}`));
  await page.getByTestId("contact-id").fill(CONTACT_A_VIEWER);
  await page.getByTestId("read-contact").click();
  await contact.seen;
  await select.selectOption(TENANT_B);
  const delivered = page.waitForResponse((r) =>
    isPath(`/api/v1/contacts/${CONTACT_A_VIEWER}`)(r.request()),
  );
  contact.release();
  await delivered;
  await page.waitForTimeout(300);
  await expect(page.getByTestId("contact-name")).toHaveCount(0);
  await expect(page.getByTestId("contact-error")).toHaveCount(0);
  const inB = await readContact(page, CONTACT_B);
  expect(inB.status).toBe(200);
  await expect(page.getByTestId("contact-name")).toBeVisible();
});

test("F03 ending the session while /me is held never restores the profile", async ({ page }) => {
  const me = await hold(page, isPath("/api/v1/me"));
  await signIn(page, "tenant-a-operator");
  await me.seen;
  await interceptLogout(page, "204");
  await page.getByTestId("logout").click();
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  const delivered = page.waitForResponse((r) => isPath("/api/v1/me")(r.request()));
  me.release();
  await delivered;
  await page.waitForTimeout(300);
  await expect(page.getByTestId("subject")).toHaveCount(0);
  await expect(page.getByTestId("tenant")).toHaveCount(0);
  await expect(page.getByTestId("actions")).toHaveCount(0);
});
