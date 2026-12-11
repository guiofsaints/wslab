"use client";

import { createApiClient, type VersionInfo } from "@wslab/api-client";
import { Badge } from "@wslab/ui/badge";
import { Button } from "@wslab/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@wslab/ui/card";
import { useCallback, useEffect, useState } from "react";

type Readiness =
  | { state: "ready"; observed: number; expected: number }
  | { state: "degraded"; reason: string }
  | { state: "unreachable" };

type Status =
  | { phase: "loading" }
  | { phase: "loaded"; version: VersionInfo | null; readiness: Readiness; checkedAt: string };

const api = createApiClient();

async function loadStatus(): Promise<Status> {
  const [versionResult, readyResult] = await Promise.allSettled([
    api.GET("/version", { cache: "no-store" }),
    api.GET("/health/ready", { cache: "no-store" }),
  ]);
  const version =
    versionResult.status === "fulfilled" && versionResult.value.data
      ? versionResult.value.data
      : null;
  let readiness: Readiness = { state: "unreachable" };
  if (readyResult.status === "fulfilled") {
    const { data, error, response } = readyResult.value;
    if (data) {
      readiness = {
        state: "ready",
        observed: data.observedSchemaVersion,
        expected: data.expectedSchemaVersion,
      };
    } else if (response.status === 503 && error && "reason" in error) {
      readiness = { state: "degraded", reason: String(error.reason) };
    }
  }
  return { phase: "loaded", version, readiness, checkedAt: new Date().toISOString() };
}

export function StatusPanel() {
  const [status, setStatus] = useState<Status>({ phase: "loading" });
  const [refreshing, setRefreshing] = useState(false);

  const refresh = useCallback(async () => {
    setRefreshing(true);
    try {
      setStatus(await loadStatus());
    } finally {
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    let active = true;
    loadStatus().then((s) => {
      if (active) setStatus(s);
    });
    return () => {
      active = false;
    };
  }, []);

  return (
    <Card aria-busy={status.phase === "loading" || refreshing}>
      <CardHeader className="flex-row items-center justify-between">
        <CardTitle>Environment</CardTitle>
        <Button variant="outline" size="sm" onClick={refresh} disabled={refreshing}>
          {refreshing ? "Refreshing…" : "Refresh status"}
        </Button>
      </CardHeader>
      <CardContent>
        <div role="status" aria-live="polite">
          {status.phase === "loading" ? (
            <p data-testid="status-loading">Loading status from the API…</p>
          ) : (
            <StatusDetails status={status} />
          )}
        </div>
      </CardContent>
    </Card>
  );
}

function StatusDetails({ status }: { status: Extract<Status, { phase: "loaded" }> }) {
  const { version, readiness } = status;
  return (
    <div className="flex flex-col gap-4">
      <p className="flex items-center gap-2" data-testid="readiness">
        <span className="font-medium">Readiness:</span>
        {readiness.state === "ready" && (
          <Badge tone="success" data-state="ready">
            Ready
          </Badge>
        )}
        {readiness.state === "degraded" && (
          <Badge tone="warning" data-state="degraded">
            Degraded: {readiness.reason}
          </Badge>
        )}
        {readiness.state === "unreachable" && (
          <Badge tone="danger" data-state="unreachable">
            API unreachable
          </Badge>
        )}
      </p>
      {version ? (
        <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
          <Row
            label="Environment"
            value={`${version.environmentId} (${version.environmentKind})`}
            id="environment"
          />
          <Row label="Runtime target" value={version.runtimeTarget} id="runtime-target" />
          <Row
            label="Source"
            value={`${version.sourceState} · ${version.sourceRevision ?? "no commit (unborn)"}`}
            id="source"
          />
          <Row label="Source content" value={version.sourceContentDigest} id="source-digest" />
          <Row label="Release" value={version.releaseId} id="release" />
          <Row label="Configuration" value={version.configVersion} id="config-version" />
          <Row label="Contract" value={version.contractVersion} id="contract-version" />
          <Row label="Expected schema" value={String(version.schemaVersion)} id="schema-version" />
        </dl>
      ) : (
        <p data-testid="version-unavailable">Version information is unavailable.</p>
      )}
      <p className="text-xs">Checked at {status.checkedAt}</p>
    </div>
  );
}

function Row({ label, value, id }: { label: string; value: string; id: string }) {
  return (
    <>
      <dt className="font-medium">{label}</dt>
      <dd className="break-all font-mono" data-testid={id}>
        {value}
      </dd>
    </>
  );
}
