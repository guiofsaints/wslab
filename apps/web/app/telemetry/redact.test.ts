import assert from "node:assert/strict";
import { test } from "node:test";
import type { ReadableSpan } from "@opentelemetry/sdk-trace";
import { redactingExporter, redactSpan, stripQuery } from "./redact.ts";

const marker = "P04F02SENTINEL";

function span(): ReadableSpan {
  return {
    name: `GET /?code=${marker}`,
    kind: 1,
    spanContext: () => ({ traceId: "1".repeat(32), spanId: "2".repeat(16), traceFlags: 1 }),
    startTime: [0, 0],
    endTime: [0, 1],
    status: { code: 0 },
    attributes: {
      "http.target": `/?wslabmarker=${marker}`,
      "url.full": `https://localhost:8443/login/callback?code=${marker}#state=${marker}`,
      "url.query": `code=${marker}`,
      "http.method": "GET",
    },
    links: [],
    events: [{ name: "e", time: [0, 0], attributes: { "http.url": `https://x/?q=${marker}` } }],
    duration: [0, 1],
    ended: true,
    resource: {} as ReadableSpan["resource"],
    instrumentationScope: { name: "next.js" },
    droppedAttributesCount: 0,
    droppedEventsCount: 0,
    droppedLinksCount: 0,
  };
}

test("stripQuery drops query and fragment only", () => {
  assert.equal(stripQuery("/a/b?x=1#y"), "/a/b");
  assert.equal(stripQuery("/a#y?x"), "/a");
  assert.equal(stripQuery("/plain"), "/plain");
});

test("exported spans carry no query value in names or attributes", () => {
  const exported: ReadableSpan[] = [];
  const exporter = redactingExporter({
    export: (spans, done) => {
      exported.push(...spans);
      done({ code: 0 });
    },
    shutdown: async () => {},
  });
  exporter.export([span()], () => {});
  const [got] = exported;
  assert.ok(got && exported.length === 1);
  assert.ok(!JSON.stringify(got).includes(marker));
  assert.equal(got.name, "GET /");
  assert.equal(got.attributes["http.target"], "/");
  assert.equal(got.attributes["url.full"], "https://localhost:8443/login/callback");
  assert.equal(got.attributes["url.query"], undefined);
  assert.equal(got.attributes["http.method"], "GET");
  assert.equal(redactSpan(span()).spanContext().spanId, "2".repeat(16));
});
