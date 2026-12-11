import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";

// WSLAB-P08 P08-C12 (P08-A06): the study's operator tools over their
// public hosts with the operator SSO realm wslab-ops. The operator account
// (group wslab-operators) and, when WSLAB_TOOL_VIEWER_PASSWORD_FILE names its
// password, a viewer account (group wslab-viewers) sign in with Keycloak's
// own form; each password is read from a private file on the operator
// device and never printed. The viewer's wrong-role request is an Argo CD
// sync with dryRun set, so even a broken policy changes nothing. Selected
// only with WSLAB_TOOL_ACCESS=1 (ops/evidence/p08/harness/access.sh).

test.skip(process.env.WSLAB_TOOL_ACCESS !== "1", "tool access runs only for the P08 evidence");

const DOMAIN = "wslab.tmp.site";
const ARGOCD = `https://argocd.${DOMAIN}`;
const GRAFANA = `https://grafana.${DOMAIN}`;
const ISSUER = `https://sso.${DOMAIN}/auth/realms/wslab-ops`;

const allPersonas = [
  {
    role: "operator",
    user: "demo",
    file: "WSLAB_TOOL_OPERATOR_PASSWORD_FILE",
    grafana: "Admin",
    sync: "yes",
  },
  {
    role: "viewer",
    user: "p08-viewer",
    file: "WSLAB_TOOL_VIEWER_PASSWORD_FILE",
    grafana: "Viewer",
    sync: "no",
  },
] as const;
// Without a viewer account (none exists unless the owner created one) the
// viewer's tests are not defined, so the run's count says which ran.
const personas = allPersonas.filter(
  (p) => p.role === "operator" || process.env.WSLAB_TOOL_VIEWER_PASSWORD_FILE,
);

function secret(env: string): string {
  const f = process.env[env];
  if (!f) throw new Error(`${env} is not set`);
  return readFileSync(f, "utf8").trim();
}

let lastLogin = 0;
async function ssoLogin(page: Page, user: string, password: string) {
  await page.waitForURL((u) => u.href.startsWith(`${ISSUER}/protocol/openid-connect/auth`));
  await expect(page.locator("#kc-form-login")).toBeVisible();
  // The edge bans more than 30 login requests a minute from one address.
  const wait = lastLogin + 3_000 - Date.now();
  if (wait > 0) await new Promise((r) => setTimeout(r, wait));
  lastLogin = Date.now();
  await page.locator("#username").fill(user);
  await page.locator("#password").fill(password);
  await page.locator("#kc-login").click();
}

for (const p of personas) {
  test(`${p.role}: Grafana role ${p.grafana} through operator SSO`, async ({ page }) => {
    test.setTimeout(90_000);
    await page.goto(`${GRAFANA}/login/generic_oauth`);
    await ssoLogin(page, p.user, secret(p.file));
    await page.waitForURL((u) => u.origin === GRAFANA && !u.pathname.startsWith("/login"));
    const orgs = await page.request.get(`${GRAFANA}/api/user/orgs`);
    expect(orgs.status()).toBe(200);
    const role = ((await orgs.json()) as { role: string }[]).map((o) => o.role);
    console.log(`${p.role} grafana orgs roles ${JSON.stringify(role)}`);
    expect(role).toEqual([p.grafana]);
    const dash = await page.request.get(`${GRAFANA}/api/search?query=WSLAB&type=dash-db`);
    const titles = ((await dash.json()) as { title: string }[]).map((d) => d.title).sort();
    console.log(`${p.role} grafana dashboards ${JSON.stringify(titles)}`);
    expect(titles.length).toBeGreaterThanOrEqual(3);
    const ds = await page.request.get(`${GRAFANA}/api/datasources`);
    console.log(`${p.role} grafana GET /api/datasources ${ds.status()}`);
    expect(ds.status()).toBe(p.role === "operator" ? 200 : 403);
  });

  test(`${p.role}: Argo CD ${p.role === "operator" ? "admin" : "readonly"} through operator SSO`, async ({
    page,
  }) => {
    test.setTimeout(90_000);
    await page.goto(
      `${ARGOCD}/auth/login?return_url=${encodeURIComponent(`${ARGOCD}/applications`)}`,
    );
    await ssoLogin(page, p.user, secret(p.file));
    await page.waitForURL((u) => u.origin === ARGOCD && u.pathname.startsWith("/applications"));
    const apps = await page.request.get(`${ARGOCD}/api/v1/applications?fields=items.metadata.name`);
    expect(apps.status()).toBe(200);
    const names = ((await apps.json()) as { items: { metadata: { name: string } }[] }).items.map(
      (a) => a.metadata.name,
    );
    console.log(`${p.role} argocd applications ${names.length}`);
    expect(names).toContain("wslab-main-app");
    // AccountService CanI: /api/v1/account/can-i/{resource}/{action}/{project}/{app}
    // (the CLI's `can-i sync applications` order is not the API's).
    const can = await page.request.get(
      `${ARGOCD}/api/v1/account/can-i/applications/sync/wslab-platform/wslab-probes`,
    );
    expect(can.status(), "Argo CD can-i answered").toBe(200);
    const answer = ((await can.json()) as { value: string }).value;
    console.log(`${p.role} argocd can-i sync wslab-probes ${answer}`);
    expect(answer).toBe(p.sync);
    if (p.role === "viewer") {
      const sync = await page.request.post(`${ARGOCD}/api/v1/applications/wslab-probes/sync`, {
        data: { dryRun: true },
      });
      console.log(`viewer argocd POST sync (dryRun) ${sync.status()}`);
      expect(sync.status()).toBe(403);
    }
  });
}

test("no session: tool APIs refuse and the telemetry backends have no public route", async ({
  request,
}) => {
  // Grafana runs with GF_METRICS_ENABLED=false, so /metrics is no route of its
  // own: Grafana sends an anonymous page request to its login page on the
  // same origin (Location /login?redirectTo=%2Fmetrics).
  const toLogin = (s: number, location: string) => {
    const u = new URL(location, GRAFANA);
    return s === 302 && u.origin === GRAFANA && u.pathname === "/login";
  };
  const probes: [string, string, (s: number, location: string) => boolean][] = [
    ["GET", `${GRAFANA}/api/datasources`, (s) => s === 401],
    [
      "GET",
      `${GRAFANA}/api/datasources/proxy/uid/prometheus/api/v1/query?query=up`,
      (s) => s === 401,
    ],
    ["GET", `${GRAFANA}/metrics`, (s, l) => s === 401 || s === 404 || toLogin(s, l)],
    ["GET", `${ARGOCD}/api/v1/applications`, (s) => s === 401],
    ["POST", `${ARGOCD}/api/webhook`, (s) => s === 403],
    ["GET", `https://temporal.${DOMAIN}/api/v1/namespaces`, (s) => s === 401],
    ["POST", `https://otlp.${DOMAIN}/v1/traces`, (s) => s === 404],
    ["GET", `https://prometheus.${DOMAIN}/api/v1/query?query=up`, (s) => s === 404],
    ["GET", `https://loki.${DOMAIN}/loki/api/v1/labels`, (s) => s === 404],
  ];
  // Every probe runs and is logged; the test fails at the end if any answer
  // is not a refusal or a missing route.
  for (const [method, url, ok] of probes) {
    const r = await request.fetch(url, { method, maxRedirects: 0, failOnStatusCode: false });
    const location = r.headers()["location"] ?? "";
    console.log(`anonymous ${method} ${url} ${r.status()}${location ? ` -> ${location}` : ""}`);
    expect.soft(ok(r.status(), location), `${method} ${url} answered ${r.status()}`).toBe(true);
  }
});
