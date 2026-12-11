// Browser half of the WSLAB-P03 MCP OAuth journey (driven by tests/mcp).
//
// Reads one JSON request from stdin: {"url": <authorization URL>,
// "persona": <fixture username>, "until": <redirect URI prefix>,
// "intercept": <bool>}. Opens the URL in a real Chrome with TLS verification
// enabled (the project CA is trusted through `make trust`), submits
// Keycloak's real login form when it appears, and waits for the browser to
// reach the redirect URI.
//
// - intercept=false: the browser loads the redirect URI itself; the caller's
//   loopback listener receives the authorization response directly.
// - intercept=true: the authorization server's redirect (Location header)
//   is captured from the response and written to file descriptor 3, a
//   private pipe owned by the caller (used for the web client's https
//   callback). On Windows, which cannot pass that descriptor, the caller
//   names a new file in its own temporary directory instead
//   (WSLAB_BROWSER_CAPTURE_FILE), created exclusively with mode 0600. The web callback page that then loads cannot redeem the code:
//   it holds no matching state or PKCE verifier.
//
// Nothing secret is written to stdout/stderr: the password is read from the
// environment's private fixture directory and only typed into the form; the
// authorization URL, code, state and callback query never leave memory except
// through fd 3 or that file. Tracing, screenshots and HAR capture stay off.
import { readFileSync, writeFileSync, writeSync } from "node:fs";
import { join } from "node:path";
import { chromium } from "@playwright/test";

const req = JSON.parse(readFileSync(0, "utf8"));
const dir = process.env.WSLAB_FIXTURE_PASSWORD_DIR;
if (!dir || !req.url || !req.until) {
  console.error("mcp-browser-login: incomplete request");
  process.exit(2);
}

const browser = await chromium.launch({
  channel: process.env.WSLAB_E2E_CHANNEL ?? "chrome",
  headless: true,
});
let rc = 1;
try {
  const context = await browser.newContext({ ignoreHTTPSErrors: false });
  const page = await context.newPage();
  let captured = false;
  if (req.intercept) {
    page.on("response", (r) => {
      const loc = r.headers()["location"];
      if (!captured && r.status() >= 300 && r.status() < 400 && loc?.startsWith(req.until)) {
        captured = true;
        const file = process.env.WSLAB_BROWSER_CAPTURE_FILE;
        if (file) writeFileSync(file, loc + "\n", { flag: "wx", mode: 0o600 });
        else writeSync(3, loc + "\n");
      }
    });
  }
  await page.goto(req.url);
  const form = page.locator("#kc-form-login");
  const reached = page.waitForURL((u) => u.href.startsWith(req.until), { timeout: 30_000 });
  if (req.persona && (await form.isVisible().catch(() => false))) {
    await page.locator("#username").fill(req.persona);
    await page.locator("#password").fill(readFileSync(join(dir, req.persona), "utf8").trim());
    await page.locator("#kc-login").click();
  }
  await reached;
  if (req.intercept && !captured) throw new Error("redirect not captured");
  console.log("mcp-browser-login: redirect reached");
  rc = 0;
} catch (e) {
  // Error names only: messages can embed URLs with protocol parameters.
  console.error(`mcp-browser-login: ${e?.name ?? "error"} before the redirect was reached`);
} finally {
  await browser.close();
}
process.exit(rc);
