// Next.js instrumentation hook: initializes OpenTelemetry once per server
// process, only in the Node.js runtime (never in client bundles).
export async function register() {
  if (process.env.NEXT_RUNTIME === "nodejs") {
    await import("./instrumentation.node");
  }
}
