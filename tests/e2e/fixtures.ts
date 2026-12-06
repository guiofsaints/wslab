import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page } from "@playwright/test";

// Synthetic fixture identities (database/seeds/p02-fixtures.json). Passwords
// are read from the environment's private fixture directory and only typed
// into Keycloak's login form; they are never logged or asserted on.
export type Persona =
  "tenant-a-operator" | "tenant-a-viewer" | "tenant-b-operator" | "foreign-operator";

export const TENANT_A = "0a000000-0000-4000-8000-00000000000a";
export const TENANT_B = "0b000000-0000-4000-8000-00000000000b";
export const CONTACT_A_VIEWER = "c0a00001-0000-4000-8000-000000000001";
export const CONTACT_A_OTHER = "c0a00002-0000-4000-8000-000000000002";
export const CONTACT_B = "c0b00001-0000-4000-8000-000000000001";
export const CALLBACK = "/login/callback";

export function password(p: Persona): string {
  const dir = process.env.RDV2_FIXTURE_PASSWORD_DIR;
  if (!dir)
    throw new Error("RDV2_FIXTURE_PASSWORD_DIR not set: run through `make test-e2e ENV=<id>`");
  return readFileSync(join(dir, p), "utf8").trim();
}

export function envId(): string {
  const id = process.env.RDV2_ENV_ID;
  if (!id) throw new Error("RDV2_ENV_ID not set: run through `make test-e2e ENV=<id>`");
  return id;
}

/** Submits Keycloak's real login form. */
export async function submitLogin(page: Page, persona: Persona) {
  await expect(page.locator("#kc-form-login")).toBeVisible();
  await page.locator("#username").fill(persona);
  await page.locator("#password").fill(password(persona));
  await page.locator("#kc-login").click();
}

/**
 * Collects console errors other than the browser's own report of an
 * expected protected-API status, so unexpected client errors fail a test.
 */
export function watchConsole(page: Page) {
  const errors: string[] = [];
  page.on("console", (m) => {
    if (m.type() !== "error") return;
    if (
      /Failed to load resource: the server responded with a status of (401|403|404)/.test(m.text())
    )
      return;
    errors.push(m.text());
  });
  return errors;
}

/** Signs in from the home page through the real browser flow. */
export async function signIn(page: Page, persona: Persona) {
  await page.goto("/");
  await page.getByTestId("login").click();
  await submitLogin(page, persona);
  await page.waitForURL((u) => u.pathname === "/" && u.hash === "");
  await expect(page.getByTestId("subject")).toHaveText(/^[0-9a-f-]{36}$/);
}

/** Reads a contact through the UI and returns the API response body. */
export async function readContact(page: Page, id: string) {
  await page.getByTestId("contact-id").fill(id);
  const [resp] = await Promise.all([
    page.waitForResponse((r) => new URL(r.url()).pathname === `/api/v1/contacts/${id}`),
    page.getByTestId("read-contact").click(),
  ]);
  return {
    status: resp.status(),
    body: (await resp.json()) as Record<string, unknown>,
    headers: resp.headers(),
  };
}

/** Values that must never be persisted by the application in the browser. */
export async function applicationStorage(page: Page) {
  return page.evaluate(() => {
    const dump = (s: Storage) => Object.keys(s).map((k) => `${k}=${s.getItem(k)}`);
    return { local: dump(localStorage), session: dump(sessionStorage), cookie: document.cookie };
  });
}
