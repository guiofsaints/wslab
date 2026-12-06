import { expect, test } from "@playwright/test";
import {
  CALLBACK,
  CONTACT_A_OTHER,
  CONTACT_A_VIEWER,
  CONTACT_B,
  TENANT_A,
  TENANT_B,
  applicationStorage,
  envId,
  readContact,
  signIn,
  submitLogin,
  watchConsole,
} from "./fixtures";

// Real Keycloak browser login (Authorization Code + PKCE S256) through the
// TLS entry. Traces, HAR, screenshots and storage state are off (see
// playwright.config.ts); assertions never print tokens or passwords.

test("operator: Code+PKCE S256 login, /me and sensitive contact read; tokens only in memory", async ({
  page,
}) => {
  const errors = watchConsole(page);
  const realm = `rdv2-${envId()}`;
  let authorize: URL | undefined;
  let callback: URL | undefined;
  page.on("request", (r) => {
    const u = new URL(r.url());
    if (u.pathname === `/auth/realms/${realm}/protocol/openid-connect/auth`) authorize = u;
    if (u.pathname === CALLBACK && r.isNavigationRequest()) callback = u;
  });

  await signIn(page, "tenant-a-operator");

  // Exact protocol parameters sent by the adapter.
  const q = authorize?.searchParams;
  expect(q?.get("client_id")).toBe(`rdv2-web-${envId()}`);
  expect(q?.get("redirect_uri")).toBe(`https://localhost:8443${CALLBACK}`);
  expect(q?.get("response_type")).toBe("code");
  expect(q?.get("response_mode")).toBe("fragment");
  expect(q?.get("code_challenge_method")).toBe("S256");
  expect(q?.get("code_challenge")).toMatch(/^[A-Za-z0-9_-]{43}$/);
  expect(q?.get("state")).toBeTruthy();
  expect(q?.get("nonce")).toBeTruthy();
  // The authorization response is in the fragment (never sent to a server)
  // and was removed from the address bar after processing.
  expect(callback?.search).toBe("");
  expect(page.url()).toBe("https://localhost:8443/");

  await expect(page.getByTestId("tenant")).toHaveText(TENANT_A);
  await expect(page.getByTestId("actions")).toContainText("contacts:read-sensitive");

  const res = await readContact(page, CONTACT_A_VIEWER);
  expect(res.status).toBe(200);
  expect(res.headers["cache-control"]).toBe("no-store");
  expect(typeof res.body.email).toBe("string");
  await expect(page.getByTestId("contact-email")).toBeVisible();

  // Operator A cannot read tenant B.
  expect((await readContact(page, CONTACT_B)).status).toBe(404);

  // No application token persistence: storage holds no JWT and no transient
  // keycloak-js transaction entry remains after the callback.
  const storage = await applicationStorage(page);
  expect(JSON.stringify(storage)).not.toMatch(/eyJ[A-Za-z0-9_-]{10,}/);
  expect(storage.local.filter((k) => k.startsWith("kc-callback-"))).toEqual([]);
  // Cookies outside Keycloak's own realm path would be application cookies.
  const cookies = await page.context().cookies("https://localhost:8443/");
  expect(cookies.filter((c) => !c.path.startsWith("/auth/realms/"))).toEqual([]);
  expect(errors).toEqual([]);
});

test("viewer: assigned record without the email property; other records give one safe 404", async ({
  page,
}) => {
  const errors = watchConsole(page);
  await signIn(page, "tenant-a-viewer");
  // Badges render without separators; the P04 grant set adds executions:read.
  await expect(page.getByTestId("actions")).toHaveText("contacts:readexecutions:read");

  const ok = await readContact(page, CONTACT_A_VIEWER);
  expect(ok.status).toBe(200);
  expect(Object.keys(ok.body).sort()).toEqual(["contactId", "displayName"]);
  await expect(page.getByTestId("contact-name")).toBeVisible();
  await expect(page.getByTestId("contact-email")).toHaveCount(0);
  expect(await page.content()).not.toContain("@tenant-a.rdv2.test");

  const bodies = new Set<string>();
  for (const id of [CONTACT_A_OTHER, CONTACT_B, "c0ffffff-0000-4000-8000-000000000009"]) {
    const r = await readContact(page, id);
    expect(r.status).toBe(404);
    expect(r.body.code).toBe("contact_not_found");
    bodies.add(JSON.stringify(r.body));
    await expect(page.getByTestId("contact-error")).toHaveText(
      "Contact not found or not available to you.",
    );
  }
  expect(bodies.size).toBe(1);
  expect(errors).toEqual([]);
});

test("tenant B operator: reads its own contact, never tenant A's", async ({ page }) => {
  await signIn(page, "tenant-b-operator");
  await expect(page.getByTestId("tenant")).toHaveText(TENANT_B);
  const own = await readContact(page, CONTACT_B);
  expect(own.status).toBe(200);
  expect(typeof own.body.email).toBe("string");
  const foreign = await readContact(page, CONTACT_A_VIEWER);
  expect(foreign.status).toBe(404);
  expect(foreign.body.code).toBe("contact_not_found");
});

test("reload drops the in-memory session; sign-in again uses Keycloak SSO without a password", async ({
  page,
}) => {
  await signIn(page, "tenant-a-operator");
  await page.reload();
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  await expect(page.getByTestId("subject")).toHaveCount(0);
  await page.getByTestId("login").click();
  // SSO session cookie at Keycloak: no login form, straight back.
  await page.waitForURL((u) => u.pathname === "/" && u.hash === "");
  await expect(page.getByTestId("subject")).toBeVisible();
});

test("logout clears identity and data, ends the SSO session at Keycloak", async ({ page }) => {
  await signIn(page, "tenant-a-operator");
  expect((await readContact(page, CONTACT_A_VIEWER)).status).toBe(200);
  await page.getByTestId("logout").click();
  await page.waitForURL((u) => u.pathname === "/");
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  await expect(page.getByTestId("contact-name")).toHaveCount(0);
  // The SSO session ended: signing in asks for credentials again.
  await page.getByTestId("login").click();
  await expect(page.locator("#kc-form-login")).toBeVisible();
});

test("late contact response after logout cannot restore data, even if remote logout fails", async ({
  page,
}) => {
  await signIn(page, "tenant-a-operator");
  let release!: () => void;
  const held = new Promise<void>((r) => (release = r));
  await page.route(`**/api/v1/contacts/${CONTACT_A_VIEWER}`, async (route) => {
    const response = await route.fetch();
    await held;
    await route.fulfill({ response });
  });
  // Simulate an unreachable remote logout: the navigation produces no page.
  await page.route("**/protocol/openid-connect/logout**", (route) =>
    route.fulfill({ status: 204 }),
  );
  await page.getByTestId("contact-id").fill(CONTACT_A_VIEWER);
  await page.getByTestId("read-contact").click();
  await page.getByTestId("logout").click();
  await expect(page.getByTestId("auth-anonymous")).toBeVisible();
  release();
  await page.waitForTimeout(500);
  await expect(page.getByTestId("contact-name")).toHaveCount(0);
  await expect(page.getByTestId("subject")).toHaveCount(0);
  expect(JSON.stringify(await applicationStorage(page))).not.toMatch(/eyJ[A-Za-z0-9_-]{10,}/);
});

test("refresh success: an expiring access token is refreshed before the API call", async ({
  page,
}) => {
  await page.clock.install({ time: Date.now() });
  await signIn(page, "tenant-a-operator");
  let refreshes = 0;
  page.on("request", (r) => {
    if (
      r.url().endsWith("/protocol/openid-connect/token") &&
      (r.postData() ?? "").includes("grant_type=refresh_token")
    )
      refreshes += 1;
  });
  // Access tokens live 300 s; move the browser clock into the 30 s window.
  await page.clock.fastForward(290_000);
  const res = await readContact(page, CONTACT_A_VIEWER);
  expect(res.status).toBe(200);
  expect(refreshes).toBe(1);
});

test("refresh failure ends the session safely without a 401 loop", async ({ page }) => {
  await page.clock.install({ time: Date.now() });
  await signIn(page, "tenant-a-operator");
  let apiCalls = 0;
  page.on("request", (r) => {
    if (new URL(r.url()).pathname.startsWith("/api/v1/contacts/")) apiCalls += 1;
  });
  await page.route("**/protocol/openid-connect/token", (route) =>
    (route.request().postData() ?? "").includes("grant_type=refresh_token")
      ? route.fulfill({
          status: 400,
          contentType: "application/json",
          body: '{"error":"invalid_grant"}',
        })
      : route.continue(),
  );
  await page.clock.fastForward(290_000);
  await page.getByTestId("contact-id").fill(CONTACT_A_VIEWER);
  await page.getByTestId("read-contact").click();
  await expect(page.getByTestId("auth-anonymous")).toContainText("Your session expired");
  await expect(page.getByTestId("contact-name")).toHaveCount(0);
  expect(apiCalls).toBe(0);
});

test("callback errors and forged state show a safe message and clean the URL", async ({ page }) => {
  for (const fragment of [
    "#error=access_denied&error_description=denied&state=forged",
    "#state=forged&code=forged-code&session_state=x",
  ]) {
    await page.goto("about:blank"); // a fresh document, as after a real redirect
    await page.goto(CALLBACK + fragment);
    await expect(page.getByTestId("callback-error")).toBeVisible();
    await expect(page.getByTestId("callback-error")).not.toContainText("forged");
    expect(new URL(page.url()).hash).toBe("");
    expect(page.url()).toBe(`https://localhost:8443${CALLBACK}`);
  }
});
