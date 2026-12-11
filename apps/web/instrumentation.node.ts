import { randomUUID } from "node:crypto";
import { context, diag, DiagLogLevel, propagation, trace } from "@opentelemetry/api";
import { AsyncLocalStorageContextManager } from "@opentelemetry/context-async-hooks";
import { W3CTraceContextPropagator } from "@opentelemetry/core";
import { OTLPTraceExporter } from "@opentelemetry/exporter-trace-otlp-http";
import { resourceFromAttributes } from "@opentelemetry/resources";
import { BatchSpanProcessor, TracerProvider } from "@opentelemetry/sdk-trace";
import { ATTR_SERVICE_NAME, ATTR_SERVICE_VERSION } from "@opentelemetry/semantic-conventions";
import { redactingExporter } from "./app/telemetry/redact";

// Runtime-only identity: supplied by the environment at start, never baked
// into the image or the browser bundle. Telemetry stays disabled (for example
// during `next build`) unless the runtime provides the identity.
const env = process.env;
const endpoint = env.WSLAB_OTLP_ENDPOINT;

if (endpoint && env.WSLAB_ENV_ID && env.WSLAB_RELEASE_ID) {
  const resource = resourceFromAttributes({
    [ATTR_SERVICE_NAME]: "wslab-web",
    "service.namespace": env.WSLAB_SERVICE_NAMESPACE ?? "",
    // One value per started process; not shared with the API or across restarts.
    "service.instance.id": randomUUID(),
    [ATTR_SERVICE_VERSION]: env.WSLAB_RELEASE_ID,
    "deployment.environment.name": env.WSLAB_DEPLOYMENT_TIER ?? "",
    "wslab.environment.id": env.WSLAB_ENV_ID,
    "wslab.runtime.target": env.WSLAB_RUNTIME_TARGET ?? "",
    "wslab.release.id": env.WSLAB_RELEASE_ID,
    ...(env.WSLAB_SOURCE_REVISION ? { "wslab.source.revision": env.WSLAB_SOURCE_REVISION } : {}),
  });
  const provider = new TracerProvider({
    resource,
    spanProcessors: [
      new BatchSpanProcessor({
        // Query strings and fragments are removed from span names and URL
        // attributes before export (WSLAB-P03 F02).
        exporter: redactingExporter(
          new OTLPTraceExporter({ url: `${endpoint}/v1/traces`, timeoutMillis: 3000 }),
        ),
        scheduledDelayMillis: 1000,
        exportTimeoutMillis: 3000,
        maxQueueSize: 2048,
      }),
    ],
  });
  // Exporter failures (for example an unreachable collector) are logged as
  // structured warnings instead of being silently dropped.
  const jsonLog =
    (level: string) =>
    (message: string, ...args: unknown[]) =>
      console.log(
        JSON.stringify({
          level,
          msg: "telemetry diagnostic",
          detail: [message, ...args.map(String)].join(" "),
          "service.name": "wslab-web",
        }),
      );
  diag.setLogger(
    {
      error: jsonLog("ERROR"),
      warn: jsonLog("WARN"),
      info: () => {},
      debug: () => {},
      verbose: () => {},
    },
    DiagLogLevel.WARN,
  );
  context.setGlobalContextManager(new AsyncLocalStorageContextManager().enable());
  propagation.setGlobalPropagator(new W3CTraceContextPropagator());
  trace.setGlobalTracerProvider(provider);

  const shutdown = (signal: string) => {
    const started = Date.now();
    const timeout = new Promise<string>((resolve) => setTimeout(() => resolve("timeout"), 3000));
    Promise.race([provider.shutdown().then(() => "flushed"), timeout]).then((result) => {
      console.log(
        JSON.stringify({
          level: "INFO",
          msg: "telemetry shutdown",
          signal,
          result,
          duration_ms: Date.now() - started,
          "service.name": "wslab-web",
        }),
      );
    });
  };
  process.once("SIGTERM", () => shutdown("SIGTERM"));
  console.log(
    JSON.stringify({
      level: "INFO",
      msg: "telemetry started",
      "service.name": "wslab-web",
      "wslab.environment.id": env.WSLAB_ENV_ID,
      "wslab.release.id": env.WSLAB_RELEASE_ID,
    }),
  );
}
