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
const endpoint = env.RDV2_OTLP_ENDPOINT;

if (endpoint && env.RDV2_ENV_ID && env.RDV2_RELEASE_ID) {
  const resource = resourceFromAttributes({
    [ATTR_SERVICE_NAME]: "rdv2-web",
    "service.namespace": env.RDV2_SERVICE_NAMESPACE ?? "",
    // One value per started process; not shared with the API or across restarts.
    "service.instance.id": randomUUID(),
    [ATTR_SERVICE_VERSION]: env.RDV2_RELEASE_ID,
    "deployment.environment.name": env.RDV2_DEPLOYMENT_TIER ?? "",
    "rdv2.environment.id": env.RDV2_ENV_ID,
    "rdv2.runtime.target": env.RDV2_RUNTIME_TARGET ?? "",
    "rdv2.release.id": env.RDV2_RELEASE_ID,
    ...(env.RDV2_SOURCE_REVISION ? { "rdv2.source.revision": env.RDV2_SOURCE_REVISION } : {}),
  });
  const provider = new TracerProvider({
    resource,
    spanProcessors: [
      new BatchSpanProcessor({
        // Query strings and fragments are removed from span names and URL
        // attributes before export (RDV2-WS-P03 F02).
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
          "service.name": "rdv2-web",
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
          "service.name": "rdv2-web",
        }),
      );
    });
  };
  process.once("SIGTERM", () => shutdown("SIGTERM"));
  console.log(
    JSON.stringify({
      level: "INFO",
      msg: "telemetry started",
      "service.name": "rdv2-web",
      "rdv2.environment.id": env.RDV2_ENV_ID,
      "rdv2.release.id": env.RDV2_RELEASE_ID,
    }),
  );
}
