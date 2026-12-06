"use client";

import type { ContactView, Me } from "@rdv2/api-client";
import { Badge } from "@rdv2/ui/badge";
import { Button } from "@rdv2/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@rdv2/ui/card";
import { useCallback, useEffect, useState } from "react";
import {
  SessionEndedError,
  advanceGeneration,
  currentGeneration,
  login,
  logout,
  protectedApi,
  rejectedByApi,
} from "./auth/session";
import { useSession } from "./auth/use-session";

// Synthetic fixture identifiers (database/seeds/p02-fixtures.json), offered
// as shortcuts only; any identifier can be typed. Go decides visibility.
const DEFAULT_CONTACT = "c0a00001-0000-4000-8000-000000000001";
const FIXTURE_CONTACTS = [
  { id: "c0a00001-0000-4000-8000-000000000001", label: "Tenant A, assigned to the viewer" },
  { id: "c0a00002-0000-4000-8000-000000000002", label: "Tenant A, not assigned to the viewer" },
  { id: "c0b00001-0000-4000-8000-000000000001", label: "Tenant B" },
];

type Result =
  | { kind: "none" }
  | { kind: "loading" }
  | { kind: "contact"; contact: ContactView }
  | { kind: "error"; message: string };

const ERROR_MESSAGES: Record<string, string> = {
  contact_not_found: "Contact not found or not available to you.",
  action_forbidden: "Your membership does not allow reading contacts.",
  tenant_selection_required: "Select a tenant first.",
  invalid_request: "Enter a valid contact identifier.",
  identity_unavailable: "Identity service is unavailable. Try again shortly.",
};

function problemMessage(code: unknown) {
  return (
    (typeof code === "string" && ERROR_MESSAGES[code]) || "The request could not be completed."
  );
}

export function AuthPanel() {
  const session = useSession();
  return (
    <Card aria-busy={session.status === "initializing"}>
      <CardHeader className="flex-row items-center justify-between">
        <CardTitle>Identity and contacts</CardTitle>
        {session.status === "authenticated" ? (
          <Button variant="outline" size="sm" onClick={logout} data-testid="logout">
            Sign out
          </Button>
        ) : session.status === "anonymous" ? (
          <Button size="sm" onClick={login} data-testid="login">
            Sign in
          </Button>
        ) : null}
      </CardHeader>
      <CardContent>
        <div role="status" aria-live="polite">
          {session.status === "initializing" && (
            <p data-testid="auth-loading">Loading identity configuration…</p>
          )}
          {session.status === "unavailable" && (
            <p data-testid="auth-unavailable">{session.message}</p>
          )}
          {session.status === "anonymous" && (
            <p data-testid="auth-anonymous">
              {session.notice ? `${session.notice} ` : ""}Not signed in ({session.config.realm}).
            </p>
          )}
        </div>
        {/* Keyed by subject: any identity change remounts and drops every private value. */}
        {session.status === "authenticated" && (
          <SignedIn key={session.subject} subject={session.subject} realm={session.config.realm} />
        )}
      </CardContent>
    </Card>
  );
}

function SignedIn({ subject, realm }: { subject: string; realm: string }) {
  const [me, setMe] = useState<Me | null>(null);
  const [meError, setMeError] = useState<string | null>(null);
  const [tenant, setTenant] = useState<string>("");
  const [contactId, setContactId] = useState(DEFAULT_CONTACT);
  const [result, setResult] = useState<Result>({ kind: "none" });

  useEffect(() => {
    const gen = currentGeneration();
    protectedApi
      .GET("/api/v1/me", { cache: "no-store" })
      .then(({ data, response }) => {
        if (gen !== currentGeneration()) return;
        if (response.status === 401) return rejectedByApi(gen);
        if (!data) return setMeError("Your profile could not be loaded.");
        setMe(data);
        setTenant(data.selectedTenantId ?? "");
      })
      .catch((e: unknown) => {
        if (gen !== currentGeneration() || e instanceof SessionEndedError) return;
        setMeError("Your profile could not be loaded.");
      });
  }, []);

  const selectTenant = useCallback((t: string) => {
    advanceGeneration(); // a late contact response for the old tenant is dropped
    setTenant(t);
    setResult({ kind: "none" });
  }, []);

  const read = useCallback(async () => {
    const gen = advanceGeneration();
    setResult({ kind: "loading" });
    try {
      const { data, error, response } = await protectedApi.GET("/api/v1/contacts/{contactId}", {
        params: {
          path: { contactId: contactId.trim() },
          header: tenant ? { "X-Rdv2-Tenant": tenant } : {},
        },
        cache: "no-store",
      });
      if (gen !== currentGeneration()) return;
      if (response.status === 401) {
        rejectedByApi(gen);
        return;
      }
      if (data) setResult({ kind: "contact", contact: data });
      else
        setResult({
          kind: "error",
          message: problemMessage(error && "code" in error ? error.code : undefined),
        });
    } catch (e) {
      if (gen !== currentGeneration() || e instanceof SessionEndedError) return;
      setResult({ kind: "error", message: "The request could not be completed." });
    }
  }, [contactId, tenant]);

  const selected = me?.memberships.find((m) => m.tenantId === tenant);

  return (
    <>
      <div className="flex flex-col gap-4">
        <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
          <dt className="font-medium">Subject</dt>
          <dd className="break-all font-mono" data-testid="subject">
            {subject}
          </dd>
          <dt className="font-medium">Realm</dt>
          <dd className="font-mono" data-testid="realm">
            {realm}
          </dd>
          <dt className="font-medium">Tenant</dt>
          <dd data-testid="tenant">
            {me && me.memberships.length > 1 ? (
              <select
                aria-label="Tenant"
                className="rounded border px-2 py-1"
                value={tenant}
                onChange={(e) => selectTenant(e.target.value)}
              >
                <option value="">Select a tenant</option>
                {me.memberships.map((m) => (
                  <option key={m.tenantId} value={m.tenantId}>
                    {m.tenantId}
                  </option>
                ))}
              </select>
            ) : (
              <span className="break-all font-mono">{me ? tenant || "No membership" : "…"}</span>
            )}
          </dd>
          <dt className="font-medium">Actions</dt>
          <dd className="flex flex-wrap gap-2" data-testid="actions">
            {selected?.actions.map((a) => (
              <Badge key={a} tone="success">
                {a}
              </Badge>
            )) ?? <span>None</span>}
          </dd>
        </dl>
        {meError && <p data-testid="me-error">{meError}</p>}
      </div>
      <form
        className="mt-6 flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          void read();
        }}
      >
        <label className="flex flex-col gap-1 text-sm font-medium">
          Contact identifier
          <input
            className="rounded border px-2 py-1 font-mono"
            list="fixture-contacts"
            value={contactId}
            onChange={(e) => {
              advanceGeneration();
              setContactId(e.target.value);
              setResult({ kind: "none" });
            }}
            data-testid="contact-id"
          />
          <datalist id="fixture-contacts">
            {FIXTURE_CONTACTS.map((c) => (
              <option key={c.id} value={c.id} label={c.label} />
            ))}
          </datalist>
        </label>
        <div>
          <Button
            type="submit"
            size="sm"
            disabled={result.kind === "loading"}
            data-testid="read-contact"
          >
            Read contact
          </Button>
        </div>
        <div aria-live="polite" data-testid="contact-result">
          {result.kind === "loading" && <p>Loading…</p>}
          {result.kind === "error" && <p data-testid="contact-error">{result.message}</p>}
          {result.kind === "contact" && (
            <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm sm:grid-cols-[max-content_1fr]">
              <dt className="font-medium">Name</dt>
              <dd data-testid="contact-name">{result.contact.displayName}</dd>
              {result.contact.email !== undefined && (
                <>
                  <dt className="font-medium">Email</dt>
                  <dd data-testid="contact-email">{result.contact.email}</dd>
                </>
              )}
            </dl>
          )}
        </div>
      </form>
    </>
  );
}
