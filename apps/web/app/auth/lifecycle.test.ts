// Deterministic lifecycle regressions (run with `node --test`, see the
// package's `test` script). The fake adapter reproduces the ordering of the
// pinned keycloak-js 26.2.5 adapter (lib/keycloak.js):
//
// - updateToken(): on success #setToken() installs the new access, refresh
//   and ID tokens and onAuthRefreshSuccess runs *before* the returned promise
//   resolves; on failure onAuthRefreshError runs before it rejects;
// - clearToken(): acts only when an access token is present, removes all
//   three tokens and then calls onAuthLogout.
//
// A fake that merely returned a token string would miss the defect these
// tests guard against. Assertions compare booleans and synthetic labels,
// never real tokens.
import { test } from "node:test";
import assert from "node:assert/strict";
import { AuthLifecycle, SessionEndedError } from "./lifecycle.ts";

type Held = { release: () => void; fail: () => void };

class FakeAdapter {
  token?: string;
  refreshToken?: string;
  idToken?: string;
  onReady?: unknown;
  onAuthSuccess?: unknown;
  onAuthError?: unknown;
  onAuthRefreshSuccess?: unknown;
  onAuthRefreshError?: unknown;
  onAuthLogout?: unknown;
  onTokenExpired?: unknown;
  onActionUpdate?: unknown;
  readonly held: Held[] = [];
  refreshRequests = 0;
  #round = 0;
  #queue: { resolve: (v: boolean) => void; reject: (e: Error) => void }[] = [];

  readonly name: string;

  constructor(name: string) {
    this.name = name;
    this.#set(`${name}-access-0`, `${name}-refresh-0`, `${name}-id-0`);
  }

  #set(access?: string, refresh?: string, id?: string) {
    this.token = access;
    this.refreshToken = refresh;
    this.idToken = id;
  }

  hasTokens() {
    return Boolean(this.token || this.refreshToken || this.idToken);
  }

  // Always refreshes (as when the token is inside the validity window); the
  // network response is held until the test releases or fails it.
  updateToken(): Promise<boolean> {
    if (!this.refreshToken) return Promise.reject(new Error("no refresh token"));
    let settle!: { resolve: (v: boolean) => void; reject: (e: Error) => void };
    const promise = new Promise<boolean>((resolve, reject) => (settle = { resolve, reject }));
    this.#queue.push(settle);
    if (this.#queue.length === 1) {
      this.refreshRequests += 1;
      const round = ++this.#round;
      this.held.push({
        release: () => {
          this.#set(
            `${this.name}-access-${round}`,
            `${this.name}-refresh-${round}`,
            `${this.name}-id-${round}`,
          );
          (this.onAuthRefreshSuccess as (() => void) | undefined)?.();
          for (const p of this.#queue.splice(0)) p.resolve(true);
        },
        fail: () => {
          this.#set(); // a 400 refresh response clears the adapter first
          (this.onAuthRefreshError as (() => void) | undefined)?.();
          for (const p of this.#queue.splice(0)) p.reject(new Error("refresh failed"));
        },
      });
    }
    return promise;
  }

  async clearToken() {
    if (this.token) {
      this.#set();
      (this.onAuthLogout as (() => void) | undefined)?.();
    }
  }
}

const tick = () => new Promise((r) => setImmediate(r));
const neverExpires = () => assert.fail("onExpired must not run");

test("a refresh released after logout cannot leave tokens on the retired adapter", async () => {
  const lc = new AuthLifecycle<FakeAdapter>();
  const a = new FakeAdapter("a");
  lc.activate(a);
  const pending = lc.accessToken(30, neverExpires);
  await tick();
  lc.retire(); // logout or session end while the refresh is in flight
  await tick();
  assert.equal(a.hasTokens(), false, "retire removes the current tokens");
  a.held[0]!.release(); // the adapter reinstalls tokens before resolving
  await assert.rejects(pending, SessionEndedError);
  assert.equal(a.hasTokens(), false, "late tokens are scrubbed after settlement");
  assert.equal(lc.adapter, null);
});

test("a late refresh of the old adapter never touches a replacement session", async () => {
  const lc = new AuthLifecycle<FakeAdapter>();
  const a = new FakeAdapter("a");
  let oldLogoutCalls = 0;
  a.onAuthLogout = () => (oldLogoutCalls += 1);
  a.onAuthRefreshSuccess = () => assert.fail("retired callback ran");
  lc.activate(a);
  const pending = lc.accessToken(30, neverExpires);
  await tick();
  lc.retire();

  const b = new FakeAdapter("b");
  let newLogoutCalls = 0;
  b.onAuthLogout = () => (newLogoutCalls += 1);
  const epochB = lc.activate(b);

  a.held[0]!.release();
  await assert.rejects(pending, SessionEndedError);
  assert.equal(a.hasTokens(), false, "old adapter scrubbed");
  assert.equal(oldLogoutCalls, 0, "old callbacks were neutralized before they could run");
  assert.equal(b.token, "b-access-0", "new session keeps its access token");
  assert.equal(b.refreshToken, "b-refresh-0");
  assert.equal(b.idToken, "b-id-0");
  assert.equal(newLogoutCalls, 0);
  assert.equal(typeof b.onAuthLogout, "function", "new callbacks intact");
  assert.equal(lc.isCurrent(b, epochB), true);

  // Scrubbing is a no-op for the active adapter, whoever asks.
  await lc.scrub(b);
  assert.equal(b.token, "b-access-0");
});

test("a late refresh failure of the old adapter does not end the new session", async () => {
  const lc = new AuthLifecycle<FakeAdapter>();
  const a = new FakeAdapter("a");
  lc.activate(a);
  const pending = lc.accessToken(30, () => assert.fail("old failure ended a session"));
  await tick();
  lc.retire();
  const b = new FakeAdapter("b");
  const epochB = lc.activate(b);
  a.held[0]!.fail();
  await assert.rejects(pending, SessionEndedError);
  assert.equal(lc.isCurrent(b, epochB), true);
  assert.equal(b.token, "b-access-0");
});

test("concurrent callers share one refresh of the current session", async () => {
  const lc = new AuthLifecycle<FakeAdapter>();
  const a = new FakeAdapter("a");
  const epoch = lc.activate(a);
  const first = lc.accessToken(30, neverExpires);
  const second = lc.accessToken(30, neverExpires);
  await tick();
  assert.equal(a.refreshRequests, 1);
  a.held[0]!.release();
  assert.deepEqual(await Promise.all([first, second]), ["a-access-1", "a-access-1"]);
  assert.equal(lc.isCurrent(a, epoch), true);
});

test("a refresh failure of the current session ends it exactly once", async () => {
  const lc = new AuthLifecycle<FakeAdapter>();
  const a = new FakeAdapter("a");
  lc.activate(a);
  let ended = 0;
  const onExpired = () => {
    ended += 1;
    lc.retire();
  };
  const first = lc.accessToken(30, onExpired);
  const second = lc.accessToken(30, onExpired);
  await tick();
  a.held[0]!.fail();
  await assert.rejects(first, SessionEndedError);
  await assert.rejects(second, SessionEndedError);
  assert.equal(ended, 1);
  assert.equal(a.hasTokens(), false);
});

test("retire can keep the logout hint until the protocol request is prepared", async () => {
  const lc = new AuthLifecycle<FakeAdapter>();
  const a = new FakeAdapter("a");
  a.onAuthLogout = () => assert.fail("retired callback ran");
  lc.activate(a);
  const retired = lc.retire({ keepTokens: true });
  assert.equal(retired, a);
  assert.equal(lc.adapter, null, "no new protected call can start");
  await assert.rejects(lc.accessToken(30, neverExpires), SessionEndedError);
  assert.equal(a.idToken, "a-id-0", "hint still available to prepare the logout request");
  assert.equal(a.onAuthLogout, undefined);
  await lc.scrub(a);
  assert.equal(a.hasTokens(), false);
});

test("an adapter retired during initialization is scrubbed when its result arrives", async () => {
  const lc = new AuthLifecycle<FakeAdapter>();
  const a = new FakeAdapter("a");
  const epoch = lc.activate(a);
  lc.retire({ keepTokens: true }); // e.g. environment replaced while init ran
  assert.equal(lc.isCurrent(a, epoch), false);
  await lc.scrub(a);
  assert.equal(a.hasTokens(), false);
});
