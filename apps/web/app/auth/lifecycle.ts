// Authentication lifecycle for one browser document, kept independent of the
// adapter implementation so its ordering rules are testable without a
// browser (lifecycle.test.ts).
//
// The pinned keycloak-js 26.2.5 adapter installs refreshed tokens on itself
// *before* the promise returned by updateToken() resolves. Rejecting a stale
// result in the caller therefore does not remove those tokens. This module
// gives every adapter instance an explicit lifetime instead:
//
// - `activate` installs an adapter and starts a new epoch;
// - `retire` ends it: the epoch changes, the adapter's callbacks are
//   neutralized and its tokens are removed (or kept just long enough to
//   prepare a protocol request, see `retire({ keepTokens: true })`);
// - every asynchronous completion re-checks `isCurrent(adapter, epoch)`; a
//   late result on a retired adapter is scrubbed again after it settles and
//   can never install an identity on, or end, the active adapter.

/** Adapter callbacks that a retired instance must never run. */
export const ADAPTER_CALLBACKS = [
  "onReady",
  "onAuthSuccess",
  "onAuthError",
  "onAuthRefreshSuccess",
  "onAuthRefreshError",
  "onAuthLogout",
  "onTokenExpired",
  "onActionUpdate",
] as const;

type CallbackName = (typeof ADAPTER_CALLBACKS)[number];

/** The subset of the keycloak-js adapter this lifecycle relies on. */
export type SessionAdapter = {
  token?: string;
  refreshToken?: string;
  idToken?: string;
  updateToken(minValidity: number): Promise<boolean>;
  clearToken(): Promise<void>;
} & { [K in CallbackName]?: unknown };

export class SessionEndedError extends Error {
  constructor() {
    super("session ended");
  }
}

function neutralize(adapter: SessionAdapter) {
  for (const name of ADAPTER_CALLBACKS) adapter[name] = undefined;
}

export class AuthLifecycle<A extends SessionAdapter> {
  #epoch = 0;
  #active: A | null = null;

  /** Current epoch; it changes on every activation and retirement. */
  get epoch(): number {
    return this.#epoch;
  }

  /** The active adapter, or null after a retirement. */
  get adapter(): A | null {
    return this.#active;
  }

  /** Installs `adapter` as the active instance, retiring any previous one. */
  activate(adapter: A): number {
    this.retire();
    this.#epoch += 1;
    this.#active = adapter;
    return this.#epoch;
  }

  /** True only while `adapter` is still the active instance of `epoch`. */
  isCurrent(adapter: A, epoch: number): boolean {
    return this.#active === adapter && this.#epoch === epoch;
  }

  /**
   * Ends the active instance synchronously: new protected work sees no
   * adapter, the epoch changes and the instance's callbacks are neutralized.
   * Its tokens are removed immediately unless `keepTokens` is set, in which
   * case the caller must call `scrub` once the protocol request that needs
   * them (the logout hint) has been prepared, and also when it fails.
   */
  retire(options: { keepTokens?: boolean } = {}): A | null {
    const adapter = this.#active;
    this.#epoch += 1;
    this.#active = null;
    if (!adapter) return null;
    neutralize(adapter);
    if (!options.keepTokens) void this.scrub(adapter);
    return adapter;
  }

  /**
   * Removes every token from an instance that is no longer active. Calling it
   * for the active instance does nothing, so a late result can never clear a
   * newer session.
   */
  async scrub(adapter: A): Promise<void> {
    if (this.#active === adapter) return;
    neutralize(adapter);
    try {
      await adapter.clearToken();
    } catch {
      // The adapter clears its fields before anything that can fail; there
      // is nothing more to undo and nothing safe to report.
    }
  }

  /**
   * Returns an access token valid for at least `minValidity` seconds for the
   * active instance, refreshing through the adapter (which shares one
   * refresh between concurrent callers). `onExpired` runs once when the
   * refresh of the *current* instance fails. A completion that arrives after
   * the instance was retired is scrubbed and rejected.
   */
  async accessToken(minValidity: number, onExpired: () => void): Promise<string> {
    const adapter = this.#active;
    const epoch = this.#epoch;
    if (!adapter) throw new SessionEndedError();
    try {
      await adapter.updateToken(minValidity);
    } catch {
      if (this.isCurrent(adapter, epoch)) onExpired();
      else await this.scrub(adapter);
      throw new SessionEndedError();
    }
    if (!this.isCurrent(adapter, epoch)) {
      await this.scrub(adapter);
      throw new SessionEndedError();
    }
    if (!adapter.token) throw new SessionEndedError();
    return adapter.token;
  }
}
