import type { Attributes } from "@opentelemetry/api";
import type { ReadableSpan, SpanExporter } from "@opentelemetry/sdk-trace";

// URL-bearing attributes the web runtime (Next.js and HTTP instrumentation)
// may record. Their query string and fragment are dropped before export:
// a query can carry a one-time authorization code or another private value
// (RDV2-WS-P03 finding F02), and the web journey never needs it in telemetry.
const urlKeys = ["http.target", "http.url", "url.full", "url.path", "next.route", "next.rsc"];
const dropKeys = ["url.query", "url.fragment"];

/** Returns s without its query string and fragment. */
export function stripQuery(s: string): string {
  const i = s.search(/[?#]/);
  return i < 0 ? s : s.slice(0, i);
}

function redactAttributes(attrs: Attributes): Attributes {
  const out: Attributes = {};
  for (const [k, v] of Object.entries(attrs)) {
    if (dropKeys.includes(k)) continue;
    out[k] = urlKeys.includes(k) && typeof v === "string" ? stripQuery(v) : v;
  }
  return out;
}

/** A copy of span whose name and URL attributes carry no query or fragment. */
export function redactSpan(span: ReadableSpan): ReadableSpan {
  return {
    name: stripQuery(span.name),
    kind: span.kind,
    spanContext: () => span.spanContext(),
    parentSpanContext: span.parentSpanContext,
    startTime: span.startTime,
    endTime: span.endTime,
    status: span.status,
    attributes: redactAttributes(span.attributes),
    links: span.links,
    events: span.events.map((e) => ({
      ...e,
      attributes: e.attributes && redactAttributes(e.attributes),
    })),
    duration: span.duration,
    ended: span.ended,
    resource: span.resource,
    instrumentationScope: span.instrumentationScope,
    droppedAttributesCount: span.droppedAttributesCount,
    droppedEventsCount: span.droppedEventsCount,
    droppedLinksCount: span.droppedLinksCount,
  };
}

/** Wraps an exporter so every exported span is redacted first. */
export function redactingExporter(inner: SpanExporter): SpanExporter {
  return {
    export: (spans, done) => inner.export(spans.map(redactSpan), done),
    shutdown: () => inner.shutdown(),
    forceFlush: inner.forceFlush ? () => inner.forceFlush!() : undefined,
  };
}
