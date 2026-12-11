// Browser-only authentication session around the official keycloak-js
// adapter (Authorization Code + PKCE S256). Tokens live only in the adapter
// instance in memory; nothing is written to application storage, cookies,
// URLs or Next server state. keycloak-js itself keeps transient
// `kc-callback-<state>` transaction entries (state, nonce, PKCE verifier) in
// localStorage between the redirect and the callback and deletes them when
// the callback is processed.
//
// Each adapter instance has an explicit lifetime (./lifecycle.ts): logout,
// a failed refresh and a rejected token retire it at once, its callbacks are
// neutralized and its tokens are removed, also when a late initialization or
// refresh installs them again after the retirement. Profile and contact
// requests are sequenced by the components that issue them.
import Keycloak, { type KeycloakInitOptions } from "keycloak-js";
import { createApiClient, createAuthenticatedApiClient, type AuthConfig } from "@wslab/api-client";
import { AuthLifecycle, SessionEndedError } from "./lifecycle";

export { SessionEndedError };

export const CALLBACK_PATH = "/login/callback";

export type SessionState =
  | { status: "initializing" }
  | { status: "unavailable"; message: string }
  | { status: "anonymous"; config: AuthConfig; notice?: string }
  | { status: "authenticated"; config: AuthConfig; subject: string };

type Listener = () => void;

let state: SessionState = { status: "initializing" };
const lifecycle = new AuthLifecycle<Keycloak>();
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

/** Authentication epoch: changes whenever the session is replaced or ends. */
export function currentEpoch() {
  return lifecycle.epoch;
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

function initOptions(): KeycloakInitOptions {
  return {
    flow: "standard",
    pkceMethod: "S256",
    responseMode: "fragment",
    checkLoginIframe: false,
    useNonce: true,
    redirectUri: callbackUrl(),
    logoutMethod: "POST",
    enableLogging: false,
  };
}

/** Creates and activates an adapter whose callbacks act only while it is current. */
function activateAdapter(config: AuthConfig) {
  const k = new Keycloak({ url: config.serverUrl, realm: config.realm, clientId: config.clientId });
  const epoch = lifecycle.activate(k);
  // A failed background refresh or a remote session end clears everything.
  k.onAuthRefreshError = () => {
    if (lifecycle.isCurrent(k, epoch)) endSession(config, "Your session expired. Sign in again.");
  };
  k.onAuthLogout = () => {
    if (lifecycle.isCurrent(k, epoch)) endSession(config, "You were signed out.");
  };
  return { k, epoch };
}

/**
 * Initializes the adapter once per page load (safe under React development
 * double effects). On the callback route keycloak-js validates state and
 * nonce and exchanges the code with its PKCE verifier.
 */
export function initSession(): Promise<void> {
  if (initPromise) return initPromise;
  initPromise = (async () => {
    let config: AuthConfig;
    try {
      config = await loadConfig();
    } catch (e) {
      setState({ status: "unavailable", message: (e as Error).message });
      return;
    }
    const { k, epoch } = activateAdapter(config);
    try {
      const authenticated = await k.init(initOptions());
      if (!lifecycle.isCurrent(k, epoch)) {
        // Retired while initializing: never install the late result.
        await lifecycle.scrub(k);
        return;
      }
      if (authenticated && k.token && k.tokenParsed?.sub) {
        setState({ status: "authenticated", config, subject: k.tokenParsed.sub });
      } else {
        setState({ status: "anonymous", config });
      }
    } catch {
      // Callback error or failed code exchange. The adapter's error object
      // can carry protocol detail; show a fixed safe message only.
      if (!lifecycle.isCurrent(k, epoch)) return void (await lifecycle.scrub(k));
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
  lifecycle.retire();
  setState({ status: "anonymous", config, notice });
}

export async function login() {
  if (state.status !== "anonymous") return;
  const { config } = state;
  let k = lifecycle.adapter;
  if (!k) {
    // The previous adapter was retired (logout or session end); a fresh one
    // starts the next sign-in. Initialization outside the callback route
    // only prepares endpoints.
    k = activateAdapter(config).k;
    await k.init(initOptions());
  }
  await k.login({ redirectUri: callbackUrl() });
}

/** The temporary logout form keycloak-js adds for a POST logout, if any. */
function logoutForms(endpoint: string, before: Set<Element>) {
  return [...document.querySelectorAll("form")].filter(
    (f) =>
      !before.has(f) &&
      f.method === "post" &&
      f.getAttribute("action") === endpoint &&
      f.querySelector('input[name="id_token_hint"]'),
  );
}

/**
 * Ends the local session first (identity, data and new protected calls),
 * then asks Keycloak to end the SSO session with an RP-initiated logout sent
 * as a POST: the ID token hint travels in the form body, never in a URL that
 * proxies or browsers could log. The adapter keeps its tokens only until it
 * has prepared and submitted that request; they are removed afterwards and
 * on failure. A resolved adapter promise means the request was submitted,
 * not that Keycloak ended the session. Already issued access tokens stay
 * valid until they expire (no revocation in P02).
 */
export async function logout() {
  const current = state;
  if (current.status !== "authenticated") return;
  const k = lifecycle.retire({ keepTokens: true });
  setState({ status: "anonymous", config: current.config, notice: "Signed out." });
  if (!k) return;
  const endpoint = k.createLogoutUrl({ logoutMethod: "POST" });
  const before = new Set<Element>(document.querySelectorAll("form"));
  try {
    await k.logout({ logoutMethod: "POST", redirectUri: window.location.origin + "/" });
  } catch {
    // Local state is already cleared; nothing protocol-specific is shown.
  } finally {
    // The browser captured the form data at submission. If the page survives
    // (for example a 204 answer), neither the form nor its field values may
    // stay behind; the values are erased too because the browser can keep a
    // detached form alive while it finishes the navigation.
    for (const form of logoutForms(endpoint, before)) {
      for (const input of form.querySelectorAll("input")) input.removeAttribute("value");
      form.remove();
    }
    await lifecycle.scrub(k);
  }
}

/**
 * Returns a usable access token for the current session, refreshing it
 * through the adapter when it expires within 30 seconds. keycloak-js queues
 * concurrent refreshes, so parallel calls share one refresh request.
 */
export async function accessToken(): Promise<string> {
  if (state.status !== "authenticated") throw new SessionEndedError();
  const { config } = state;
  return lifecycle.accessToken(30, () =>
    endSession(config, "Your session expired. Sign in again."),
  );
}

/** Reacts to a 401 from the API: end the session, never retry in a loop. */
export function rejectedByApi(epoch: number) {
  if (epoch === lifecycle.epoch && state.status === "authenticated") {
    endSession(state.config, "Your session is no longer valid. Sign in again.");
  }
}

export const protectedApi = createAuthenticatedApiClient(accessToken);
