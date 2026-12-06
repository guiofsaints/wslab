// Browser-only authentication session around the official keycloak-js
// adapter (Authorization Code + PKCE S256). Tokens live only in the adapter
// instance in memory; nothing is written to application storage, cookies,
// URLs or Next server state. keycloak-js itself keeps transient
// `kc-callback-<state>` transaction entries (state, nonce, PKCE verifier) in
// localStorage between the redirect and the callback and deletes them when
// the callback is processed.
//
// Every asynchronous completion is fenced by `generation`: logout, failed
// authentication and context changes advance it, so a late initialization,
// refresh, /me or contact response cannot restore a token, an identity or
// cleared data.
import Keycloak from "keycloak-js";
import { createApiClient, createAuthenticatedApiClient, type AuthConfig } from "@rdv2/api-client";

export const CALLBACK_PATH = "/login/callback";

export type SessionState =
  | { status: "initializing" }
  | { status: "unavailable"; message: string }
  | { status: "anonymous"; config: AuthConfig; notice?: string }
  | { status: "authenticated"; config: AuthConfig; subject: string };

type Listener = () => void;

let state: SessionState = { status: "initializing" };
let generation = 0;
let kc: Keycloak | null = null;
let initPromise: Promise<void> | null = null;
const listeners = new Set<Listener>();

function setState(next: SessionState) {
  state = next;
  for (const l of listeners) l();
}

export function subscribe(l: Listener) {
  listeners.add(l);
  return () => listeners.delete(l);
}

export function getState(): SessionState {
  return state;
}

const initialState: SessionState = { status: "initializing" };
export function getServerState(): SessionState {
  return initialState;
}

/** Current authentication/context generation (see module comment). */
export function currentGeneration() {
  return generation;
}

/** Invalidates in-flight work after a context change (tenant switch). */
export function advanceGeneration() {
  generation += 1;
  return generation;
}

const publicApi = createApiClient();

/**
 * Loads the selected environment's public identity configuration and checks
 * that it agrees with /version, so one web image serves every environment.
 */
async function loadConfig(): Promise<AuthConfig> {
  const [cfg, version] = await Promise.all([
    publicApi.GET("/api/v1/auth/config", { cache: "no-store" }),
    publicApi.GET("/version", { cache: "no-store" }),
  ]);
  if (!cfg.data || !version.data) {
    throw new Error("Identity configuration is unavailable.");
  }
  if (cfg.data.environmentId !== version.data.environmentId) {
    throw new Error("Identity configuration does not match the running environment.");
  }
  return cfg.data;
}

function callbackUrl() {
  return window.location.origin + CALLBACK_PATH;
}

function subjectOf(k: Keycloak) {
  return k.tokenParsed?.sub ?? "";
}

/**
 * Initializes the adapter once per page load (safe under React development
 * double effects). On the callback route keycloak-js validates state and
 * nonce and exchanges the code with its PKCE verifier.
 */
export function initSession(): Promise<void> {
  if (initPromise) return initPromise;
  const gen = generation;
  initPromise = (async () => {
    let config: AuthConfig;
    try {
      config = await loadConfig();
    } catch (e) {
      if (gen === generation) setState({ status: "unavailable", message: (e as Error).message });
      return;
    }
    const k = new Keycloak({
      url: config.serverUrl,
      realm: config.realm,
      clientId: config.clientId,
    });
    // A failed background refresh or remote session end clears everything.
    k.onAuthRefreshError = () => endSession(config, "Your session expired. Sign in again.");
    k.onAuthLogout = () => endSession(config, "You were signed out.");
    try {
      const authenticated = await k.init({
        flow: "standard",
        pkceMethod: "S256",
        responseMode: "fragment",
        checkLoginIframe: false,
        useNonce: true,
        redirectUri: callbackUrl(),
        enableLogging: false,
      });
      if (gen !== generation) {
        // Logged out while initializing: never install the late result.
        void k.clearToken();
        return;
      }
      kc = k;
      if (authenticated && k.token && subjectOf(k)) {
        setState({ status: "authenticated", config, subject: subjectOf(k) });
      } else {
        setState({ status: "anonymous", config });
      }
    } catch {
      // Callback error or failed code exchange. The adapter's error object
      // can carry protocol detail; show a fixed safe message only.
      if (gen !== generation) return;
      kc = k;
      setState({
        status: "anonymous",
        config,
        notice: "Sign-in could not be completed. Try again.",
      });
    }
  })();
  return initPromise;
}

function endSession(config: AuthConfig, notice: string) {
  generation += 1;
  if (kc) {
    kc.onAuthLogout = undefined;
    void kc.clearToken().catch(() => undefined);
  }
  setState({ status: "anonymous", config, notice });
}

export function login() {
  if (!kc) return;
  void kc.login({ redirectUri: callbackUrl() });
}

/**
 * Clears local tokens and identity first, then asks Keycloak to end the SSO
 * session and return to the exact post-logout location. Local state is
 * cleared even if the remote logout fails. Already issued access tokens stay
 * valid until they expire (no revocation in P02).
 */
export function logout() {
  const current = state;
  if (current.status !== "authenticated" || !kc) return;
  generation += 1;
  const k = kc;
  k.onAuthLogout = undefined;
  setState({ status: "anonymous", config: current.config, notice: "Signed out." });
  // Built before clearing so it carries id_token_hint.
  const url = k.createLogoutUrl({ redirectUri: window.location.origin + "/" });
  void k.clearToken().catch(() => undefined);
  window.location.assign(url);
}

/**
 * Returns a usable access token for the current generation, refreshing it
 * through the adapter when it expires within 30 seconds. keycloak-js queues
 * concurrent refreshes, so parallel calls share one refresh request.
 */
export async function accessToken(): Promise<string> {
  const gen = generation;
  const k = kc;
  if (!k || state.status !== "authenticated") throw new SessionEndedError();
  try {
    await k.updateToken(30);
  } catch {
    if (gen === generation && state.status === "authenticated") {
      endSession(state.config, "Your session expired. Sign in again.");
    }
    throw new SessionEndedError();
  }
  if (gen !== generation || !k.token) throw new SessionEndedError();
  return k.token;
}

export class SessionEndedError extends Error {
  constructor() {
    super("session ended");
  }
}

/** Reacts to a 401 from the API: end the session, never retry in a loop. */
export function rejectedByApi(gen: number) {
  if (gen === generation && state.status === "authenticated") {
    endSession(state.config, "Your session is no longer valid. Sign in again.");
  }
}

export const protectedApi = createAuthenticatedApiClient(accessToken);
