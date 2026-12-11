"use client";

import type { ContactView, Me } from "@wslab/api-client";
import { Badge } from "@wslab/ui/badge";
import { Button } from "@wslab/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@wslab/ui/card";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  SessionEndedError,
  currentEpoch,
  login,
  logout,
  protectedApi,
  rejectedByApi,
} from "./auth/session";
import { useSession } from "./auth/use-session";
import { FollowupPanel } from "./followup-panel";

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
          <Button variant="outline" size="sm" onClick={() => void logout()} data-testid="logout">
            Sign out
          </Button>
        ) : session.status === "anonymous" ? (
          <Button size="sm" onClick={() => void login()} data-testid="login">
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
  // Contact reads have their own sequence: a newer read, a tenant change, an
  // edit or unmounting invalidates an older response. Profile loading is not
  // affected by any of them; only the end of the session (which unmounts
  // this component, keyed by subject) or a new epoch discards it.
  const contactSeq = useRef(0);

  useEffect(() => {
    const epoch = currentEpoch();
    let active = true;
    protectedApi
      .GET("/api/v1/me", { cache: "no-store" })
      .then(({ data, response }) => {
        if (!active || epoch !== currentEpoch()) return;
        if (response.status === 401) return rejectedByApi(epoch);
        if (!data) return setMeError("Your profile could not be loaded.");
        setMe(data);
        setTenant(data.selectedTenantId ?? "");
      })
      .catch((e: unknown) => {
        if (!active || epoch !== currentEpoch() || e instanceof SessionEndedError) return;
        setMeError("Your profile could not be loaded.");
      });
    return () => {
      active = false;
      contactSeq.current += 1; // unmounting drops any contact response too
    };
  }, []);

  const selectTenant = useCallback((t: string) => {
    contactSeq.current += 1; // a late contact response for the old tenant is dropped
    setTenant(t);
    setResult({ kind: "none" });
  }, []);

  // Reads wait for the profile (memberships decide the tenant selector); a
  // failed profile load does not block them, the Go API still decides.
  const profilePending = me === null && meError === null;

  const read = useCallback(async () => {
    if (profilePending) return;
    const seq = ++contactSeq.current;
    const epoch = currentEpoch();
    const current = () => seq === contactSeq.current && epoch === currentEpoch();
    setResult({ kind: "loading" });
    try {
      const { data, error, response } = await protectedApi.GET("/api/v1/contacts/{contactId}", {
        params: {
          path: { contactId: contactId.trim() },
          header: tenant ? { "X-Wslab-Tenant": tenant } : {},
        },
        cache: "no-store",
      });
      if (!current()) return;
      if (response.status === 401) {
        rejectedByApi(epoch);
        return;
      }
      if (data) setResult({ kind: "contact", contact: data });
      else
        setResult({
          kind: "error",
          message: problemMessage(error && "code" in error ? error.code : undefined),
        });
    } catch (e) {
      if (!current() || e instanceof SessionEndedError) return;
      setResult({ kind: "error", message: "The request could not be completed." });
    }
  }, [contactId, tenant, profilePending]);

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
              contactSeq.current += 1;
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
            disabled={profilePending || result.kind === "loading"}
            data-testid="read-contact"
          >
            Read contact
          </Button>
          {profilePending && (
            <span className="ml-3 text-sm" data-testid="profile-pending">
              Loading your memberships…
            </span>
          )}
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
      {/* Keyed by tenant: a tenant change drops every pending or private response. */}
      {me && <FollowupPanel key={tenant} tenant={tenant} contactId={contactId} />}
    </>
  );
}
