"use client";

import { createApiClient, type VersionInfo } from "@wslab/api-client";
import { Badge } from "@wslab/ui/badge";
import { Button } from "@wslab/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@wslab/ui/dialog";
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

const DOT: Record<Readiness["state"] | "loading", string> = {
  loading: "bg-muted-foreground/40",
  ready: "bg-emerald-500",
  degraded: "bg-amber-500",
  unreachable: "bg-red-500",
};

const LABEL: Record<Readiness["state"] | "loading", string> = {
  loading: "Checking…",
  ready: "Operational",
  degraded: "Degraded",
  unreachable: "Offline",
};

/**
 * The runtime and build identity lives behind the footer's "System info"
 * button: the trigger shows a readiness dot, the dialog shows the details.
 */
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

  const state = status.phase === "loading" ? "loading" : status.readiness.state;

  return (
    <Dialog>
      <DialogTrigger
        render={<Button variant="ghost" size="sm" className="-mr-3 gap-2 text-xs" />}
        aria-label="System info"
      >
        <span className="relative flex size-2">
          {state === "ready" && (
            <span className="absolute inline-flex size-full animate-ping rounded-full bg-emerald-400 opacity-60 motion-reduce:hidden" />
          )}
          <span className={`relative inline-flex size-2 rounded-full ${DOT[state]}`} />
        </span>
        {LABEL[state]}
        <span className="text-muted-foreground/70">· System info</span>
      </DialogTrigger>
      <DialogContent aria-busy={status.phase === "loading" || refreshing}>
        <DialogHeader>
          <DialogTitle>System info</DialogTitle>
          <DialogDescription>
            Runtime and build identity, read from the Go API at request time.
          </DialogDescription>
        </DialogHeader>
        <div role="status" aria-live="polite">
          {status.phase === "loading" ? (
            <p className="text-sm text-muted-foreground" data-testid="status-loading">
              Loading status from the API…
            </p>
          ) : (
            <StatusDetails status={status} />
          )}
        </div>
        <div className="flex items-center justify-between gap-4 border-t border-border pt-4">
          <p className="text-xs text-muted-foreground">
            {status.phase === "loaded" ? `Checked at ${status.checkedAt}` : ""}
          </p>
          <Button variant="outline" size="sm" onClick={refresh} disabled={refreshing}>
            {refreshing ? "Refreshing…" : "Refresh status"}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function StatusDetails({ status }: { status: Extract<Status, { phase: "loaded" }> }) {
  const { version, readiness } = status;
  return (
    <div className="flex flex-col gap-4">
      <p className="flex items-center gap-2 text-sm" data-testid="readiness">
        <span className="text-muted-foreground">Readiness</span>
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
        <p className="text-sm text-muted-foreground" data-testid="version-unavailable">
          Version information is unavailable.
        </p>
      )}
    </div>
  );
}

function Row({ label, value, id }: { label: string; value: string; id: string }) {
  return (
    <>
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="font-mono text-xs leading-5 break-all" data-testid={id}>
        {value}
      </dd>
    </>
  );
}
