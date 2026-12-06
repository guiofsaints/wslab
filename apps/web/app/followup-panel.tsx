"use client";

import type { Decision, ExecutionView } from "@rdv2/api-client";
import { Badge } from "@rdv2/ui/badge";
import { Button } from "@rdv2/ui/button";
import { useCallback, useEffect, useRef, useState } from "react";
import { SessionEndedError, currentEpoch, protectedApi, rejectedByApi } from "./auth/session";

// RDV2-WS-P04 reference journey: request a synthetic follow-up proposal,
// watch the durable execution, and approve or reject the immutable proposal
// as the signed-in human. The Go API decides every permission; the buttons
// shown come only from the execution's `allowedActions`.

const TERMINAL = new Set(["succeeded", "rejected", "expired", "failed"]);
const POLL_MS = 1000;

const ERROR_MESSAGES: Record<string, string> = {
  action_forbidden: "Your membership does not allow this action.",
  contact_not_found: "Contact not found or not available to you.",
  tenant_selection_required: "Select a tenant first.",
  invalid_request: "Check the instruction and due time.",
  due_at_out_of_range: "The due time must be within the next 24 hours.",
  idempotency_conflict: "This request was already used with different content.",
  execution_not_found: "Execution not found or not available to you.",
  execution_not_awaiting_decision: "This execution is not waiting for a decision.",
  approval_expired: "The approval window has closed.",
  decision_conflict: "A different decision was already recorded.",
  revision_conflict: "The proposal revision changed; reload it.",
  approval_client_required: "Decisions are accepted only from this web application.",
  service_unavailable: "The service is temporarily unavailable. Try again.",
  identity_unavailable: "Identity service is unavailable. Try again shortly.",
};

function message(code: unknown) {
  return (
    (typeof code === "string" && ERROR_MESSAGES[code]) || "The request could not be completed."
  );
}

function codeOf(error: unknown) {
  return error && typeof error === "object" && "code" in error ? error.code : undefined;
}

export function FollowupPanel({ tenant, contactId }: { tenant: string; contactId: string }) {
  const [instruction, setInstruction] = useState("Confirm the synthetic demo meeting.");
  const [minutes, setMinutes] = useState("1");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [executionId, setExecutionId] = useState<string | null>(null);
  const [view, setView] = useState<ExecutionView | null>(null);
  // One request identity per intended request: a lost response or a second
  // click resends the same identity (and receives the same execution); an
  // edit starts a new intent.
  // The due time is fixed with the identity, so the resend is the same request.
  const intent = useRef<{ requestId: string; dueAt: string } | null>(null);
  const decisionId = useRef<{ key: string; id: string } | null>(null);
  // Any newer intent, unmount or session change drops older responses.
  const seq = useRef(0);
  const headers = tenant ? { "X-Rdv2-Tenant": tenant } : {};

  useEffect(
    () => () => {
      seq.current += 1;
    },
    [],
  );

  const edit = (fn: () => void) => {
    intent.current = null;
    fn();
  };

  const submit = useCallback(async () => {
    const mine = ++seq.current;
    const epoch = currentEpoch();
    const current = () => mine === seq.current && epoch === currentEpoch();
    intent.current ??= {
      requestId: crypto.randomUUID(),
      dueAt: new Date(Date.now() + Math.max(0, Number(minutes) || 0) * 60_000).toISOString(),
    };
    const { requestId, dueAt } = intent.current;
    setBusy(true);
    setError(null);
    try {
      const { data, error, response } = await protectedApi.POST("/api/v1/followups", {
        params: { header: headers },
        body: {
          contactId: contactId.trim(),
          instruction,
          dueAt,
          requestId,
        },
        cache: "no-store",
      });
      if (!current()) return;
      if (response.status === 401) return rejectedByApi(epoch);
      if (data) {
        setView(null);
        setExecutionId(data.executionId);
      } else setError(message(codeOf(error)));
    } catch (e) {
      if (current() && !(e instanceof SessionEndedError))
        setError("The request could not be completed.");
    } finally {
      if (current()) setBusy(false);
    }
    // headers is derived from tenant, which keys this component.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [contactId, instruction, minutes, tenant]);

  // Poll the execution until it is terminal.
  useEffect(() => {
    if (!executionId) return;
    const mine = seq.current;
    const epoch = currentEpoch();
    let stopped = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const poll = async () => {
      try {
        const { data, response } = await protectedApi.GET("/api/v1/executions/{executionId}", {
          params: { path: { executionId }, header: headers },
          cache: "no-store",
        });
        if (stopped || mine !== seq.current || epoch !== currentEpoch()) return;
        if (response.status === 401) return rejectedByApi(epoch);
        if (data) {
          setView(data);
          if (TERMINAL.has(data.state)) return;
        }
      } catch (e) {
        if (stopped || e instanceof SessionEndedError) return;
      }
      timer = setTimeout(() => void poll(), POLL_MS);
    };
    void poll();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [executionId, tenant]);

  const decide = useCallback(
    async (decision: Decision) => {
      if (!view?.proposal) return;
      const key = `${view.executionId}:${view.proposal.revision}:${decision}`;
      if (decisionId.current?.key !== key) decisionId.current = { key, id: crypto.randomUUID() };
      const epoch = currentEpoch();
      setBusy(true);
      setError(null);
      try {
        const { error, response } = await protectedApi.POST(
          "/api/v1/executions/{executionId}/decision",
          {
            params: { path: { executionId: view.executionId }, header: headers },
            body: {
              proposalRevision: view.proposal.revision,
              decision,
              requestId: decisionId.current.id,
            },
            cache: "no-store",
          },
        );
        if (epoch !== currentEpoch()) return;
        if (response.status === 401) return rejectedByApi(epoch);
        if (!response.ok) setError(message(codeOf(error)));
      } catch (e) {
        if (!(e instanceof SessionEndedError)) setError("The request could not be completed.");
      } finally {
        setBusy(false);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [view, tenant],
  );

  return (
    <section className="mt-8 flex flex-col gap-3 border-t pt-6" data-testid="followup-panel">
      <h2 className="text-lg font-semibold">Follow-up proposal</h2>
      <p className="text-sm">
        A deterministic mock provider drafts a synthetic proposal for the contact above. Nothing is
        scheduled until you approve it.
      </p>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <label className="flex flex-col gap-1 text-sm font-medium">
          Instruction
          <textarea
            className="rounded border px-2 py-1"
            rows={2}
            maxLength={4000}
            value={instruction}
            onChange={(e) => edit(() => setInstruction(e.target.value))}
            data-testid="followup-instruction"
          />
        </label>
        <label className="flex flex-col gap-1 text-sm font-medium">
          Due in minutes (0 to 1440)
          <input
            className="w-32 rounded border px-2 py-1"
            type="number"
            min={0}
            max={1440}
            value={minutes}
            onChange={(e) => edit(() => setMinutes(e.target.value))}
            data-testid="followup-minutes"
          />
        </label>
        <div>
          <Button type="submit" size="sm" disabled={busy} data-testid="followup-request">
            Request follow-up
          </Button>
        </div>
      </form>
      <div aria-live="polite" data-testid="followup-status">
        {error && <p data-testid="followup-error">{error}</p>}
        {executionId && !view && <p>Waiting for the execution…</p>}
        {view && (
          <div className="flex flex-col gap-3">
            <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
              <dt className="font-medium">Execution</dt>
              <dd className="break-all font-mono" data-testid="execution-id">
                {view.executionId}
              </dd>
              <dt className="font-medium">State</dt>
              <dd>
                <Badge tone={view.state === "succeeded" ? "success" : undefined}>
                  <span data-testid="execution-state">{view.state}</span>
                </Badge>
                {view.errorCode && (
                  <span className="ml-2 font-mono" data-testid="execution-error">
                    {view.errorCode}
                  </span>
                )}
              </dd>
              <dt className="font-medium">Due</dt>
              <dd className="font-mono">{view.dueAt}</dd>
              <dt className="font-medium">Agent</dt>
              <dd className="font-mono">
                {view.agent.definition} · {view.agent.provider} ({view.agent.modelMode})
              </dd>
              {view.proposal && (
                <>
                  <dt className="font-medium">Proposal</dt>
                  <dd data-testid="proposal-content">{view.proposal.content}</dd>
                  <dt className="font-medium">Revision</dt>
                  <dd className="font-mono">
                    {view.proposal.revision} · {view.proposal.contentHash.slice(0, 19)}…
                  </dd>
                  <dt className="font-medium">Approval closes</dt>
                  <dd className="font-mono" data-testid="approval-expires">
                    {view.proposal.approvalExpiresAt}
                  </dd>
                </>
              )}
              {view.decision && (
                <>
                  <dt className="font-medium">Decision</dt>
                  <dd data-testid="decision">{view.decision.decision}</dd>
                </>
              )}
              {view.followupId && (
                <>
                  <dt className="font-medium">Follow-up</dt>
                  <dd className="break-all font-mono" data-testid="followup-id">
                    {view.followupId}
                  </dd>
                </>
              )}
            </dl>
            {view.allowedActions.length > 0 && (
              <div className="flex gap-2">
                {view.allowedActions.includes("approve") && (
                  <Button
                    size="sm"
                    disabled={busy}
                    onClick={() => void decide("approve")}
                    data-testid="approve"
                  >
                    Approve
                  </Button>
                )}
                {view.allowedActions.includes("reject") && (
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={() => void decide("reject")}
                    data-testid="reject"
                  >
                    Reject
                  </Button>
                )}
              </div>
            )}
          </div>
        )}
      </div>
    </section>
  );
}
