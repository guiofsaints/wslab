"use client";

import type { UsageAttempt, UsageSummary } from "@rdv2/api-client";
import { useEffect, useState } from "react";
import { SessionEndedError, currentEpoch, protectedApi, rejectedByApi } from "./auth/session";

// RDV2-WS-P05: compact usage of the observed execution, read from the
// tenant-authorized usage ledger (`usage:read`). Unknown quantities and
// costs are shown as unknown, never as zero. It reloads when the execution
// or its state changes; a newer execution, unmount (logout or tenant
// change) or a session change drops late responses.

const COST: Record<string, string> = {
  not_applicable: "not applicable (deterministic mock, no inference)",
  known: "known",
  estimated: "estimated",
  partial: "partial (known subtotal plus unknown parts)",
  unknown: "unknown",
};

function units(v: number | undefined) {
  return v === undefined ? "unknown" : String(v);
}

function attemptLine(a: UsageAttempt) {
  const observed =
    a.quantitySource === "not_applicable"
      ? "no units"
      : `${a.quantitySource}: in ${units(a.inputUnits)} / out ${units(a.outputUnits)}`;
  return `${a.kind} #${a.ordinal} · ${a.outcome} · reserved in ${a.reservedInputUnits} / out ${a.reservedOutputUnits} · ${observed} · cost ${a.costStatus}`;
}

export function UsageSection({
  tenant,
  executionId,
  state,
}: {
  tenant: string;
  executionId: string;
  state: string;
}) {
  const [usage, setUsage] = useState<UsageSummary | null>(null);
  const [unavailable, setUnavailable] = useState<string | null>(null);

  useEffect(() => {
    const epoch = currentEpoch();
    let stopped = false;
    void (async () => {
      try {
        const { data, response } = await protectedApi.GET("/api/v1/usage", {
          params: { query: { executionId }, header: tenant ? { "X-Rdv2-Tenant": tenant } : {} },
          cache: "no-store",
        });
        if (stopped || epoch !== currentEpoch()) return;
        if (response.status === 401) return rejectedByApi(epoch);
        if (data) {
          setUsage(data);
          setUnavailable(null);
        } else {
          setUsage(null);
          setUnavailable(
            response.status === 403
              ? "Usage is not available to your membership."
              : "Usage could not be loaded.",
          );
        }
      } catch (e) {
        if (!stopped && !(e instanceof SessionEndedError))
          setUnavailable("Usage could not be loaded.");
      }
    })();
    return () => {
      stopped = true;
    };
  }, [tenant, executionId, state]);

  const e = usage?.executions.find((x) => x.executionId === executionId);
  return (
    <div className="flex flex-col gap-1 text-sm" data-testid="usage-section">
      <h3 className="font-medium">Usage</h3>
      {unavailable && <p data-testid="usage-unavailable">{unavailable}</p>}
      {e && (
        <>
          <p>
            Model mode <span data-testid="usage-mode">{e.modelMode}</span> · provider {e.provider} ·
            cost <span data-testid="usage-cost">{COST[e.cost.status] ?? e.cost.status}</span>
          </p>
          {e.attempts.length === 0 && <p>No attempt reserved yet.</p>}
          <ul className="font-mono" data-testid="usage-attempts">
            {e.attempts.map((a) => (
              <li key={`${a.kind}-${a.ordinal}`}>{attemptLine(a)}</li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}
