import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, type Page } from "@playwright/test";

// Synthetic fixture identities (database/seeds/p02-fixtures.json). Passwords
// are read from the environment's private fixture directory and only typed
// into Keycloak's login form; they are never logged or asserted on.
export type Persona =
  | "tenant-a-operator"
  | "tenant-a-viewer"
  | "tenant-b-operator"
  | "multi-tenant-operator"
  | "foreign-operator";

export const TENANT_A = "0a000000-0000-4000-8000-00000000000a";
export const TENANT_B = "0b000000-0000-4000-8000-00000000000b";
export const CONTACT_A_VIEWER = "c0a00001-0000-4000-8000-000000000001";
export const CONTACT_A_OTHER = "c0a00002-0000-4000-8000-000000000002";
export const CONTACT_B = "c0b00001-0000-4000-8000-000000000001";
export const CALLBACK = "/login/callback";

/**
 * The selected environment's public origin: `WSLAB_ENTRY_URL`, which
 * `make test-e2e` sets to the local entry and `ops/gcp/remote-journeys.sh`
 * to the cloud environment's host.
 */
export const ORIGIN = new URL(process.env.WSLAB_ENTRY_URL ?? "https://localhost:8443").origin;

export function password(p: Persona, dir = process.env.WSLAB_FIXTURE_PASSWORD_DIR): string {
  if (!dir)
    throw new Error("WSLAB_FIXTURE_PASSWORD_DIR not set: run through `make test-e2e ENV=<id>`");
  return readFileSync(join(dir, p), "utf8").trim();
}

export function envId(): string {
  const id = process.env.WSLAB_ENV_ID;
  if (!id) throw new Error("WSLAB_ENV_ID not set: run through `make test-e2e ENV=<id>`");
  return id;
}

/**
 * The study edge bans a client IP that sends more than 30 login or token
 * requests a minute (infra/gcp/study/edge.tf, priority 1000). A remote run
 * from one operator IP keeps at least WSLAB_LOGIN_INTERVAL_MS between its
 * logins (ops/gcp/remote-journeys.sh sets it) instead of weakening that rule.
 */
let lastLogin = 0;
async function paceLogin() {
  const wait = lastLogin + Number(process.env.WSLAB_LOGIN_INTERVAL_MS ?? 0) - Date.now();
  if (wait > 0) await new Promise((r) => setTimeout(r, wait));
  lastLogin = Date.now();
}

/** Submits Keycloak's real login form. */
export async function submitLogin(page: Page, persona: Persona, passwordDir?: string) {
  await expect(page.locator("#kc-form-login")).toBeVisible();
  await paceLogin();
  await page.locator("#username").fill(persona);
  await page.locator("#password").fill(password(persona, passwordDir));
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

/** Signs in from the home page through the real browser flow; lands in /app. */
export async function signIn(page: Page, persona: Persona) {
  await page.goto("/");
  await page.getByTestId("login").click();
  await submitLogin(page, persona);
  await page.waitForURL((u) => u.pathname === "/app" && u.hash === "");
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

/** Exact OIDC endpoint paths of the selected environment's realm. */
export function oidcPath(endpoint: "token" | "logout"): string {
  return `/auth/realms/wslab-${envId()}/protocol/openid-connect/${endpoint}`;
}

/**
 * Keeps, in test memory only, every token the page receives from the token
 * endpoint so later assertions can prove they are gone. Values are never
 * printed: callers only compare them and report booleans or counts.
 */
export function captureTokens(page: Page) {
  const tokens: string[] = [];
  const pending: Promise<void>[] = [];
  page.on("response", (r) => {
    if (new URL(r.url()).pathname !== oidcPath("token") || r.request().method() !== "POST") return;
    pending.push(
      r
        .json()
        .then((b: Record<string, unknown>) => {
          for (const k of ["access_token", "refresh_token", "id_token"]) {
            if (typeof b[k] === "string") tokens.push(b[k]);
          }
        })
        .catch(() => undefined),
    );
  });
  return {
    async all() {
      await Promise.all(pending);
      return [...tokens];
    },
  };
}

/** A distinctive slice of a JWT payload (heap snapshots keep 1024 chars). */
export function tokenMarker(jwt: string): string {
  return (jwt.split(".")[1] ?? "").slice(40, 120);
}

/**
 * Takes a heap snapshot of the page after a forced garbage collection and
 * reports how many of the given tokens are still reachable from it. Only the
 * count leaves this function.
 */
export async function tokensInHeap(page: Page, tokens: string[]): Promise<number> {
  const cdp = await page.context().newCDPSession(page);
  const chunks: string[] = [];
  cdp.on("HeapProfiler.addHeapSnapshotChunk", (e) => chunks.push(e.chunk));
  await cdp.send("HeapProfiler.enable");
  await cdp.send("HeapProfiler.collectGarbage");
  await cdp.send("HeapProfiler.takeHeapSnapshot", { reportProgress: false });
  await cdp.detach();
  const snapshot = chunks.join("");
  return tokens.filter((t) => snapshot.includes(tokenMarker(t))).length;
}

/** Counts logout forms and hint fields left in the document. */
export function leftoverLogoutForms(page: Page) {
  return page.evaluate(
    () =>
      document.querySelectorAll(
        'input[name="id_token_hint"], form[action*="openid-connect/logout"]',
      ).length,
  );
}

const JWT_IN_TEXT = /eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}/;

/** True when the document or application storage holds JWT-shaped text. */
export async function pageHoldsJwt(page: Page): Promise<boolean> {
  const storage = JSON.stringify(await applicationStorage(page));
  return JWT_IN_TEXT.test(await page.content()) || JWT_IN_TEXT.test(storage);
}
