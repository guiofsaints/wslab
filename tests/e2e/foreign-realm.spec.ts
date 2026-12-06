import { createHash, createPublicKey, randomBytes, verify } from "node:crypto";
import { expect, test } from "@playwright/test";
import { CALLBACK, CONTACT_A_VIEWER, envId, submitLogin } from "./fixtures";

// P02-A09: an unmodified access token actually issued by a second
// environment's realm (identity-only realm `rdv2-local-foreign`, provisioned
// by `make seed ENV=<id> SEED_FOREIGN=1`) is valid for its own environment
// and rejected by the selected environment's API. The token is obtained with
// a real Authorization Code + PKCE S256 flow, kept in memory only, and never
// printed. No test key or extra issuer is added to the application verifier.

const FOREIGN = "local-foreign";
const b64url = (b: Buffer) => b.toString("base64url");

test("token from a foreign environment realm is valid there and rejected here", async ({
  page,
}) => {
  expect(envId()).not.toBe(FOREIGN);
  const origin = "https://localhost:8443";
  const realmUrl = `${origin}/auth/realms/rdv2-${FOREIGN}`;
  const clientId = `rdv2-web-${FOREIGN}`;
  const redirectUri = origin + CALLBACK;

  const discovery = await page.request.get(`${realmUrl}/.well-known/openid-configuration`);
  expect(discovery.status(), "foreign realm missing: run `make seed ENV=<id> SEED_FOREIGN=1`").toBe(
    200,
  );

  // Real authorization request with PKCE S256, state and nonce.
  const verifier = b64url(randomBytes(32));
  const challenge = b64url(createHash("sha256").update(verifier).digest());
  const state = b64url(randomBytes(16));
  const auth = new URL(`${realmUrl}/protocol/openid-connect/auth`);
  for (const [k, v] of Object.entries({
    client_id: clientId,
    redirect_uri: redirectUri,
    response_type: "code",
    response_mode: "query",
    scope: "openid",
    state,
    nonce: b64url(randomBytes(16)),
    code_challenge: challenge,
    code_challenge_method: "S256",
  }))
    auth.searchParams.set(k, v);

  // Capture the authorization response from the redirect (Playwright routes
  // do not intercept redirects). The selected environment's web app finds no
  // matching keycloak-js transaction for this state, so it never redeems it.
  let code = "";
  page.on("request", (r) => {
    const u = new URL(r.url());
    if (u.pathname === CALLBACK && u.searchParams.get("state") === state)
      code = u.searchParams.get("code") ?? "";
  });
  await page.goto(auth.toString());
  await submitLogin(page, "foreign-operator");
  await expect.poll(() => code).not.toBe("");

  // Exchange in the page (same origin), keeping the token in this test only.
  await page.goto("/");
  const tokens = await page.evaluate(
    async ({ url, body }) => {
      const r = await fetch(url, { method: "POST", body: new URLSearchParams(body) });
      return { status: r.status, json: (await r.json()) as { access_token?: string } };
    },
    {
      url: `${realmUrl}/protocol/openid-connect/token`,
      body: {
        grant_type: "authorization_code",
        client_id: clientId,
        redirect_uri: redirectUri,
        code,
        code_verifier: verifier,
      },
    },
  );
  expect(tokens.status).toBe(200);
  const token = tokens.json.access_token ?? "";
  expect(token.split(".")).toHaveLength(3);

  // Test verifier for the foreign environment: its own JWKS, issuer and audience.
  const [h, p, s] = token.split(".") as [string, string, string];
  const header = JSON.parse(Buffer.from(h, "base64url").toString()) as { kid: string; alg: string };
  const claims = JSON.parse(Buffer.from(p, "base64url").toString()) as {
    iss: string;
    aud: string | string[];
    azp: string;
    exp: number;
    typ: string;
  };
  const jwks = (await (
    await page.request.get(`${realmUrl}/protocol/openid-connect/certs`)
  ).json()) as {
    keys: { kid: string }[];
  };
  const jwk = jwks.keys.find((k) => k.kid === header.kid);
  expect(header.alg).toBe("RS256");
  expect(jwk).toBeDefined();
  const signatureValid = verify(
    "RSA-SHA256",
    Buffer.from(`${h}.${p}`),
    createPublicKey({ key: jwk!, format: "jwk" }),
    Buffer.from(s, "base64url"),
  );
  expect(signatureValid).toBe(true);
  expect(claims.iss).toBe(realmUrl);
  expect([claims.aud].flat()).toContain(`rdv2-api-${FOREIGN}`);
  expect(claims.azp).toBe(clientId);
  expect(claims.typ).toBe("Bearer");
  expect(claims.exp * 1000).toBeGreaterThan(Date.now());

  // The selected environment's API rejects it before any authorization.
  for (const path of ["/api/v1/me", `/api/v1/contacts/${CONTACT_A_VIEWER}`]) {
    const r = await page.request.get(path, { headers: { Authorization: `Bearer ${token}` } });
    expect(r.status()).toBe(401);
    expect(r.headers()["www-authenticate"]).toBe(
      `Bearer realm="rdv2-${envId()}", error="invalid_token"`,
    );
    expect(((await r.json()) as { code: string }).code).toBe("invalid_token");
  }
});
